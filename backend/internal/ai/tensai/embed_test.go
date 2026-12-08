package tensai

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	tensai "github.com/mattn/tensai"
	"github.com/mattn/tensai/tokenizer"
)

type memEmbedTable struct{ m *tensai.Matrix }

func (r memEmbedTable) row(id int, dst []float32) error {
	c := r.m.Cols
	copy(dst, r.m.Data[id*c:(id+1)*c])
	return nil
}

func tinyTestEmbedder(t *testing.T) *Embedder {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	mat := func(r, c int) *tensai.Matrix {
		m := tensai.NewMatrix(r, c)
		for i := range m.Data {
			m.Data[i] = float32(rng.NormFloat64() * 0.3)
		}
		return m
	}
	ones := func(n int) []float32 {
		v := make([]float32, n)
		for i := range v {
			v[i] = 1 + float32(rng.NormFloat64()*0.1)
		}
		return v
	}
	const hs, heads, ff = 16, 2, 24
	pieces := []string{"<s>", "</s>", "a", "b", "▁"}
	tok, err := tokenizer.NewUnigram(pieces, []float32{0, 0, -1, -1, -2}, []int32{3, 3, 1, 1, 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	e := &Embedder{
		tok: tok, emb: memEmbedTable{mat(len(pieces), hs)},
		hs: hs, heads: heads, headSz: hs / heads, ff: ff, eps: 1e-5,
		window: 3, maxPos: 64, vocab: len(pieces), bos: 0, eos: 1,
		embNrm: ones(hs), outNrm: ones(hs),
	}
	for i := 0; i < 2; i++ {
		b := embedBlock{
			ffnNorm: ones(hs),
			wQKV:    mat(hs, 3*hs), wOut: mat(hs, hs),
			wUp: mat(hs, 2*ff), wDown: mat(ff, hs),
			local: i == 1,
			freq:  make([]float64, e.headSz/2),
		}
		if i > 0 {
			b.attnNorm = ones(hs)
		}
		theta := 160000.0
		if b.local {
			theta = 10000
		}
		for j := range b.freq {
			b.freq[j] = math.Pow(theta, -2*float64(j)/float64(e.headSz))
		}
		e.blocks = append(e.blocks, b)
	}
	return e
}

func TestEmbedAttendMatchesNaive(t *testing.T) {
	e := tinyTestEmbedder(t)
	const n = 11
	rng := rand.New(rand.NewPCG(3, 4))
	for _, b := range e.blocks {
		qkv := tensai.NewMatrix(n, 3*e.hs)
		for i := range qkv.Data {
			qkv.Data[i] = float32(rng.NormFloat64())
		}
		orig := append([]float32(nil), qkv.Data...)
		const split = 4
		span := make([][2]int, n)
		for t := range span {
			span[t] = [2]int{0, split}
			if t >= split {
				span[t] = [2]int{split, n}
			}
		}
		out := tensai.NewMatrix(n, e.hs)
		e.attend(&b, qkv, out, span)

		d, half := e.headSz, e.headSz/2
		rot := func(v []float32, pos int) []float64 {
			r := make([]float64, d)
			for j := 0; j < half; j++ {
				s, c := math.Sincos(float64(pos) * b.freq[j])
				x0, x1 := float64(v[j]), float64(v[j+half])
				r[j], r[j+half] = x0*c-x1*s, x1*c+x0*s
			}
			return r
		}
		row := func(t int) []float32 { return orig[t*3*e.hs : (t+1)*3*e.hs] }
		for tq := 0; tq < n; tq++ {
			for h := 0; h < e.heads; h++ {
				q := rot(row(tq)[h*d:(h+1)*d], tq-span[tq][0])
				var ws []float64
				var keys []int
				for tk := span[tq][0]; tk < span[tq][1]; tk++ {
					if b.local && (tk < tq-e.window || tk > tq+e.window) {
						continue
					}
					k := rot(row(tk)[e.hs+h*d:e.hs+(h+1)*d], tk-span[tk][0])
					var s float64
					for j := range q {
						s += q[j] * k[j]
					}
					ws = append(ws, math.Exp(s/math.Sqrt(float64(d))))
					keys = append(keys, tk)
				}
				var sum float64
				for _, w := range ws {
					sum += w
				}
				for j := 0; j < d; j++ {
					var want float64
					for i, tk := range keys {
						want += ws[i] / sum * float64(row(tk)[2*e.hs+h*d+j])
					}
					got := out.Data[tq*e.hs+h*d+j]
					if math.Abs(float64(got)-want) > 1e-4 {
						t.Fatalf("local=%v token %d head %d dim %d: %v, want %v", b.local, tq, h, j, got, want)
					}
				}
			}
		}
	}
}

func TestEmbedIDs(t *testing.T) {
	e := tinyTestEmbedder(t)
	if got, want := e.Tokenize("ab a"), []int{0, 2, 3, 4, 2, 1}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Tokenize = %v, want %v", got, want)
	}
	v, n, err := e.Embed("ab a")
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 || len(v) != e.Dim() {
		t.Fatalf("%d tokens, %d dims", n, len(v))
	}
	var sq float64
	for _, x := range v {
		sq += float64(x) * float64(x)
	}
	if math.Abs(sq-1) > 1e-5 {
		t.Errorf("squared length %v, want 1", sq)
	}
	if _, err := e.EmbedIDs([]int{0, 9, 1}); err == nil {
		t.Error("expected error for out-of-vocab token")
	}
	if _, err := e.EmbedIDs(make([]int, e.maxPos+1)); err == nil {
		t.Error("expected error for context length exceeded")
	}
}

func TestEmbedBatchMatchesSingle(t *testing.T) {
	e := tinyTestEmbedder(t)
	idss := [][]int{{0, 2, 3, 1}, {0, 4, 2, 4, 3, 2, 3, 3, 2, 4, 1}, {0, 1}}
	var alone [][]float32
	for _, ids := range idss {
		v, err := e.EmbedIDs(ids)
		if err != nil {
			t.Fatal(err)
		}
		alone = append(alone, v)
	}
	defer func(n int) { embedBatchTokens = n }(embedBatchTokens)
	for _, limit := range []int{embedBatchTokens, 12} {
		embedBatchTokens = limit
		got, err := e.EmbedBatch(idss)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(got) != len(alone) {
			t.Fatalf("limit %d: %d vectors, want %d", limit, len(got), len(alone))
		}
		for i := range alone {
			for j := range alone[i] {
				if math.Abs(float64(got[i][j]-alone[i][j])) > 1e-5 {
					t.Errorf("limit %d seq %d dim %d: %v, want %v", limit, i, j, got[i][j], alone[i][j])
				}
			}
		}
	}
}

func TestCosineSimilarity(t *testing.T) {
	a := []float32{1, 0, 0}
	b := []float32{1, 0, 0}
	c := []float32{0, 1, 0}
	if got := CosineSimilarity(a, b); math.Abs(got-1.0) > 1e-6 {
		t.Errorf("identical vectors cosine = %v, want 1.0", got)
	}
	if got := CosineSimilarity(a, c); math.Abs(got-0.0) > 1e-6 {
		t.Errorf("orthogonal vectors cosine = %v, want 0.0", got)
	}
}
