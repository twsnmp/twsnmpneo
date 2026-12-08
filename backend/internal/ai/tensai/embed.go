package tensai

import (
	"fmt"
	"math"
	"runtime"
	"sync"

	tensai "github.com/mattn/tensai"
	"github.com/mattn/tensai/encoding/gguf"
	"github.com/mattn/tensai/quant"
	"github.com/mattn/tensai/tokenizer"
)

// Embedder turns texts into unit-length embedding vectors using a ModernBERT
// encoder loaded from a GGUF file (e.g., Ruri v3).
// Nothing is cached between calls, so one Embedder is safe for concurrent use.
type Embedder struct {
	g      *gguf.File
	tok    *tokenizer.Tokenizer
	emb    embedRowReader
	hs     int
	heads  int
	headSz int
	ff     int
	eps    float64
	window int
	maxPos int
	vocab  int
	bos    int
	eos    int
	embNrm []float32
	outNrm []float32
	blocks []embedBlock
}

type embedRowReader interface {
	row(id int, dst []float32) error
}

type ggufEmbedTable struct {
	g    *gguf.File
	name string
}

func (t *ggufEmbedTable) row(id int, dst []float32) error {
	ten, err := t.g.TensorRows(t.name, id, id+1)
	if err != nil {
		return err
	}
	copy(dst, ten.Data)
	return nil
}

type embedBlock struct {
	attnNorm []float32
	ffnNorm  []float32
	wQKV     *tensai.Matrix
	qQKV     *qmat
	wOut     *tensai.Matrix
	qOut     *qmat
	wUp      *tensai.Matrix
	qUp      *qmat
	wDown    *tensai.Matrix
	qDown    *qmat
	local    bool
	freq     []float64
}

// IsEmbeddingModel reports whether the GGUF file at path holds an encoder
// supported by LoadEmbedder (modern-bert) rather than a generative model.
func IsEmbeddingModel(path string) bool {
	g, err := gguf.Open(path)
	if err != nil {
		return false
	}
	defer g.Close()
	arch, _ := g.String("general.architecture")
	return arch == "modern-bert"
}

// LoadEmbedder reads a ModernBERT GGUF file.
// bits picks the projection quantization width: 0 keeps float32 (recommended
// for highest retrieval accuracy), while 8 or 4 quantizes projections.
func LoadEmbedder(path string, bits int) (*Embedder, error) {
	g, err := gguf.Open(path)
	if err != nil {
		return nil, err
	}
	e, err := loadEmbedder(g, bits)
	if err != nil {
		_ = g.Close()
		return nil, err
	}
	return e, nil
}

func loadEmbedder(g *gguf.File, bits int) (*Embedder, error) {
	arch, _ := g.String("general.architecture")
	if arch != "modern-bert" {
		return nil, fmt.Errorf("unsupported embedding architecture %q (expected modern-bert)", arch)
	}
	meta := func(key string) int {
		n, _ := g.Int(arch + "." + key)
		return int(n)
	}
	e := &Embedder{
		g:      g,
		hs:     meta("embedding_length"),
		heads:  meta("attention.head_count"),
		ff:     meta("feed_forward_length"),
		window: meta("attention.sliding_window") / 2,
		maxPos: meta("context_length"),
	}
	layers := meta("block_count")
	if e.hs == 0 || e.heads == 0 || e.ff == 0 || layers == 0 {
		return nil, fmt.Errorf("gguf is missing %s.* dimensions", arch)
	}
	e.headSz = e.hs / e.heads
	e.eps, _ = g.Float(arch + ".attention.layer_norm_epsilon")
	if e.eps == 0 {
		e.eps = 1e-5
	}
	if act, ok := g.String(arch + ".hidden_activation"); ok && act != "gelu" && act != "geglu" {
		return nil, fmt.Errorf("unsupported %s activation %q", arch, act)
	}
	if pool, ok := g.Int(arch + ".pooling_type"); ok && pool != 1 {
		return nil, fmt.Errorf("unsupported %s pooling type %d (mean is 1)", arch, pool)
	}
	period := meta("attention.sliding_window_pattern")
	if period == 0 {
		period = 3
	}
	global, _ := g.Float(arch + ".rope.freq_base")
	local, ok := g.Float(arch + ".rope.freq_base_swa")
	if !ok {
		local = global
	}

	tok, err := buildEmbedTokenizer(g)
	if err != nil {
		return nil, err
	}
	e.tok = tok
	e.bos, e.eos = -1, -1
	if v, _ := g.KV("tokenizer.ggml.add_bos_token"); v == true {
		if id, ok := g.Int("tokenizer.ggml.bos_token_id"); ok {
			e.bos = int(id)
		}
	}
	if v, _ := g.KV("tokenizer.ggml.add_eos_token"); v == true {
		if id, ok := g.Int("tokenizer.ggml.eos_token_id"); ok {
			e.eos = int(id)
		}
	}

	vec := func(name string) ([]float32, error) {
		t, err := g.Tensor(name)
		if err != nil {
			return nil, err
		}
		return t.Data, nil
	}
	lin := func(name string) (*tensai.Matrix, *qmat, error) {
		if bits == 8 {
			if typ, shape, ok := g.Info(name); ok && len(shape) == 2 && typ == "Q8_0" && shape[1]%32 == 0 {
				if _, raw, err := g.RawTensor(name); err == nil {
					out, in := shape[0], shape[1]
					q8 := quant.NewQ8GMatrix(in, out, 0)
					repackQ8(q8, raw, out, in, 0)
					g.Release(name)
					return nil, qmatQ8G(q8), nil
				}
			}
		}
		t, err := g.Tensor(name)
		if err != nil {
			return nil, nil, err
		}
		m, err := t.Matrix()
		if err != nil {
			return nil, nil, err
		}
		g.Release(name)
		w := m.T()
		if bits == 0 {
			return w, nil, nil
		}
		return nil, quantizeMat(w, bits), nil
	}

	if e.embNrm, err = vec("token_embd_norm.weight"); err != nil {
		return nil, err
	}
	if e.outNrm, err = vec("output_norm.weight"); err != nil {
		return nil, err
	}
	e.emb = &ggufEmbedTable{g: g, name: "token_embd.weight"}
	_, shape, ok := g.Info("token_embd.weight")
	if !ok || len(shape) != 2 || shape[1] != e.hs {
		return nil, fmt.Errorf("gguf has no %d-wide token_embd.weight", e.hs)
	}
	e.vocab = shape[0]
	e.blocks = make([]embedBlock, layers)
	for i := range e.blocks {
		b := &e.blocks[i]
		p := fmt.Sprintf("blk.%d.", i)
		if i > 0 {
			if b.attnNorm, err = vec(p + "attn_norm.weight"); err != nil {
				return nil, err
			}
		}
		if b.ffnNorm, err = vec(p + "ffn_norm.weight"); err != nil {
			return nil, err
		}
		if b.wQKV, b.qQKV, err = lin(p + "attn_qkv.weight"); err != nil {
			return nil, err
		}
		if b.wOut, b.qOut, err = lin(p + "attn_output.weight"); err != nil {
			return nil, err
		}
		if b.wUp, b.qUp, err = lin(p + "ffn_up.weight"); err != nil {
			return nil, err
		}
		if b.wDown, b.qDown, err = lin(p + "ffn_down.weight"); err != nil {
			return nil, err
		}
		b.local = e.window > 0 && i%period != 0
		theta := global
		if b.local {
			theta = local
		}
		b.freq = make([]float64, e.headSz/2)
		for j := range b.freq {
			b.freq[j] = math.Pow(theta, -2*float64(j)/float64(e.headSz))
		}
	}
	return e, nil
}

func buildEmbedTokenizer(g *gguf.File) (*tokenizer.Tokenizer, error) {
	if model, _ := g.String("tokenizer.ggml.model"); model != "llama" {
		return buildGGUFTokenizer(g)
	}
	tokens := g.Strings("tokenizer.ggml.tokens")
	scores := g.Floats("tokenizer.ggml.scores")
	types64 := g.Ints("tokenizer.ggml.token_type")
	types := make([]int32, len(types64))
	for i, v := range types64 {
		types[i] = int32(v)
	}
	prefix := false
	if v, ok := g.KV("tokenizer.ggml.add_space_prefix"); ok {
		prefix, _ = v.(bool)
	}
	return tokenizer.NewUnigram(tokens, scores, types, prefix)
}

// Close releases the underlying GGUF file.
func (e *Embedder) Close() error {
	if e.g == nil {
		return nil
	}
	return e.g.Close()
}

// Dim returns the embedding vector dimension.
func (e *Embedder) Dim() int { return e.hs }

// Vocab returns the vocabulary size accepted by EmbedIDs.
func (e *Embedder) Vocab() int { return e.vocab }

// Tokenize converts text into token IDs including model framing tokens.
func (e *Embedder) Tokenize(text string) []int {
	ids := e.tok.Encode(text)
	if e.bos >= 0 {
		ids = append([]int{e.bos}, ids...)
	}
	if e.eos >= 0 {
		ids = append(ids, e.eos)
	}
	return ids
}

// Embed returns the unit-length embedding vector for text and the token count.
func (e *Embedder) Embed(text string) ([]float32, int, error) {
	ids := e.Tokenize(text)
	v, err := e.EmbedIDs(ids)
	return v, len(ids), err
}

// EmbedIDs computes the unit-length embedding vector for pre-tokenized IDs.
func (e *Embedder) EmbedIDs(ids []int) ([]float32, error) {
	vs, err := e.EmbedBatch([][]int{ids})
	if err != nil {
		return nil, err
	}
	return vs[0], nil
}

var embedBatchTokens = 2048

// EmbedBatch embeds multiple token sequences, packing them into passes up to
// embedBatchTokens per pass.
func (e *Embedder) EmbedBatch(idss [][]int) ([][]float32, error) {
	for i, ids := range idss {
		if len(ids) == 0 {
			return nil, fmt.Errorf("sequence %d: nothing to embed", i)
		}
		if e.maxPos > 0 && len(ids) > e.maxPos {
			return nil, fmt.Errorf("sequence %d: %d tokens exceeds max context %d", i, len(ids), e.maxPos)
		}
		for _, id := range ids {
			if id < 0 || id >= e.vocab {
				return nil, fmt.Errorf("sequence %d: token %d is outside vocabulary [0, %d)", i, id, e.vocab)
			}
		}
	}
	out := make([][]float32, 0, len(idss))
	for lo := 0; lo < len(idss); {
		hi, n := lo, 0
		for hi < len(idss) && (hi == lo || n+len(idss[hi]) <= embedBatchTokens) {
			n += len(idss[hi])
			hi++
		}
		vs, err := e.forward(idss[lo:hi])
		if err != nil {
			return nil, err
		}
		out = append(out, vs...)
		lo = hi
	}
	return out, nil
}

// CosineSimilarity computes the cosine similarity between two vectors.
// For unit-length vectors returned by Embed/EmbedBatch, this equals their dot product.
func CosineSimilarity(a, b []float32) float64 {
	n := min(len(a), len(b))
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		na += fa * fa
		nb += fb * fb
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func (e *Embedder) forward(idss [][]int) ([][]float32, error) {
	hs := e.hs
	var span [][2]int
	for _, ids := range idss {
		s := [2]int{len(span), len(span) + len(ids)}
		for range ids {
			span = append(span, s)
		}
	}
	n := len(span)
	x := tensai.NewMatrix(n, hs)
	t := 0
	for _, ids := range idss {
		for _, id := range ids {
			if err := e.emb.row(id, x.Data[t*hs:(t+1)*hs]); err != nil {
				return nil, err
			}
			t++
		}
	}
	a := tensai.NewMatrix(n, hs)
	e.normRows(x, x, e.embNrm)
	attn := tensai.NewMatrix(n, hs)
	gated := tensai.NewMatrix(n, e.ff)
	for i := range e.blocks {
		b := &e.blocks[i]
		if b.attnNorm != nil {
			e.normRows(a, x, b.attnNorm)
		} else {
			copy(a.Data, x.Data)
		}
		qkv := mmEmbed(a, b.wQKV, b.qQKV)
		e.attend(b, qkv, attn, span)
		addEmbedInto(x, mmEmbed(attn, b.wOut, b.qOut))

		e.normRows(a, x, b.ffnNorm)
		up := mmEmbed(a, b.wUp, b.qUp)
		ff := e.ff
		workpoolRun(n, func(lo, hi int) {
			for t := lo; t < hi; t++ {
				row := up.Data[t*2*ff : (t+1)*2*ff]
				dst := gated.Data[t*ff : (t+1)*ff]
				geluFwd(dst, row[:ff])
				for j, g := range row[ff:] {
					dst[j] *= g
				}
			}
		})
		addEmbedInto(x, mmEmbed(gated, b.wDown, b.qDown))
	}
	e.normRows(x, x, e.outNrm)

	out := make([][]float32, len(idss))
	t = 0
	for i, ids := range idss {
		sum := make([]float64, hs)
		for range ids {
			for j, v := range x.Data[t*hs : (t+1)*hs] {
				sum[j] += float64(v)
			}
			t++
		}
		var sq float64
		for _, v := range sum {
			sq += v * v
		}
		v := make([]float32, hs)
		if sq > 0 {
			inv := 1 / math.Sqrt(sq)
			for j, s := range sum {
				v[j] = float32(s * inv)
			}
		}
		out[i] = v
	}
	return out, nil
}

func mmEmbed(a *tensai.Matrix, w *tensai.Matrix, q *qmat) *tensai.Matrix {
	if q != nil {
		out := tensai.NewMatrix(a.Rows, q.cols)
		if err := q.mm(a, out); err != nil {
			panic(err)
		}
		return out
	}
	out := tensai.NewMatrix(a.Rows, w.Cols)
	at := &tensai.Tensor{Shape: []int{a.Rows, a.Cols}, Data: a.Data}
	wt := &tensai.Tensor{Shape: []int{w.Rows, w.Cols}, Data: w.Data}
	ot := &tensai.Tensor{Shape: []int{out.Rows, out.Cols}, Data: out.Data}
	if err := tensai.MatMulInto(ot, at, wt); err != nil {
		panic(err)
	}
	return out
}

func (e *Embedder) normRows(out, x *tensai.Matrix, w []float32) {
	hs := e.hs
	workpoolRun(x.Rows, func(lo, hi int) {
		for t := lo; t < hi; t++ {
			layerNormInto(out.Data[t*hs:(t+1)*hs], x.Data[t*hs:(t+1)*hs], w, e.eps)
		}
	})
}

func layerNormInto(out, x, w []float32, eps float64) {
	var mean float64
	for _, v := range x {
		mean += float64(v)
	}
	mean /= float64(len(x))
	var vr float64
	for _, v := range x {
		d := float64(v) - mean
		vr += d * d
	}
	inv := 1 / math.Sqrt(vr/float64(len(x))+eps)
	for i, v := range x {
		out[i] = float32((float64(v)-mean)*inv) * w[i]
	}
}

func addEmbedInto(x, y *tensai.Matrix) {
	for i, v := range y.Data {
		x.Data[i] += v
	}
}

func geluFwd(dst, src []float32) {
	const invSqrt2 = 1.0 / math.Sqrt2
	for i, x := range src {
		xf := float64(x)
		dst[i] = float32(0.5 * xf * (1.0 + math.Erf(xf*invSqrt2)))
	}
}

func dotVec32(a, b []float32) float32 {
	var sum float32
	for i, v := range a {
		sum += v * b[i]
	}
	return sum
}

func expShift32(dst, src []float32, maxs float32) {
	for i, v := range src {
		dst[i] = float32(math.Exp(float64(v - maxs)))
	}
}

func axpyRows32(dst, weights []float32, rows [][]float32, vOff int) {
	for i, w := range weights {
		row := rows[i][vOff : vOff+len(dst)]
		for j, v := range row {
			dst[j] += w * v
		}
	}
}

func workpoolRun(n int, fn func(lo, hi int)) {
	if n <= 0 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers <= 1 || n == 1 {
		fn(0, n)
		return
	}
	if workers > n {
		workers = n
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		lo := w * n / workers
		hi := (w + 1) * n / workers
		go func(lo, hi int) {
			defer wg.Done()
			fn(lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}

func (e *Embedder) attend(b *embedBlock, qkv, out *tensai.Matrix, span [][2]int) {
	n, hs, d := qkv.Rows, e.hs, e.headSz
	w := 3 * hs
	half := d / 2
	longest := 0
	for _, s := range span {
		if l := s[1] - s[0]; l > longest {
			longest = l
		}
	}
	workpoolRun(n, func(lo, hi int) {
		for t := lo; t < hi; t++ {
			row := qkv.Data[t*w : (t+1)*w]
			pos := float64(t - span[t][0])
			for j, f := range b.freq {
				s, c := math.Sincos(pos * f)
				for h := 0; h < 2*e.heads; h++ {
					v := row[h*d : (h+1)*d]
					x0, x1 := float64(v[j]), float64(v[j+half])
					v[j] = float32(x0*c - x1*s)
					v[j+half] = float32(x1*c + x0*s)
				}
			}
		}
	})
	rows := make([][]float32, n)
	for t := range rows {
		rows[t] = qkv.Data[t*w : (t+1)*w]
	}
	scale := float32(1 / math.Sqrt(float64(d)))
	workpoolRun(n*e.heads, func(lo, hi int) {
		scores := make([]float32, longest)
		for item := lo; item < hi; item++ {
			t, h := item/e.heads, item%e.heads
			from, to := span[t][0], span[t][1]
			if b.local {
				from = max(from, t-e.window)
				to = min(to, t+e.window+1)
			}
			q := rows[t][h*d : (h+1)*d]
			kOff, vOff := hs+h*d, 2*hs+h*d
			si := scores[:to-from]
			maxs := float32(math.Inf(-1))
			for j := from; j < to; j++ {
				s := dotVec32(q, rows[j][kOff:kOff+d]) * scale
				si[j-from] = s
				if s > maxs {
					maxs = s
				}
			}
			expShift32(si, si, maxs)
			var sum float32
			for _, v := range si {
				sum += v
			}
			inv := 1 / sum
			for i := range si {
				si[i] *= inv
			}
			dst := out.Data[t*hs+h*d : t*hs+(h+1)*d]
			clear(dst)
			axpyRows32(dst, si, rows[from:to], vOff)
		}
	})
}
