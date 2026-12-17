export interface FFTResultItem {
  period: number;
  frequency: number;
  magnitude: number;
}

/**
 * Pure TypeScript Radix-2 Cooley-Tukey FFT on power-of-two truncated signal.
 */
export const doFFT = (signal: number[], sampleRate: number): FFTResultItem[] => {
  if (!signal || signal.length < 2 || sampleRate <= 0) return [];
  const np2 = 1 << (31 - Math.clz32(signal.length));
  if (np2 < 2) return [];
  const data = signal.slice(signal.length - np2);

  const re = new Float64Array(np2);
  const im = new Float64Array(np2);
  for (let i = 0; i < np2; i++) {
    re[i] = Number.isFinite(data[i]) ? data[i] : 0;
  }

  // Bit-reversal permutation
  for (let i = 1, j = 0; i < np2; i++) {
    let bit = np2 >> 1;
    for (; j & bit; bit >>= 1) {
      j ^= bit;
    }
    j ^= bit;
    if (i < j) {
      const tr = re[i];
      re[i] = re[j];
      re[j] = tr;
    }
  }

  // Iterative Butterfly
  for (let len = 2; len <= np2; len <<= 1) {
    const ang = (-2 * Math.PI) / len;
    const wlenRe = Math.cos(ang);
    const wlenIm = Math.sin(ang);
    for (let i = 0; i < np2; i += len) {
      let wRe = 1;
      let wIm = 0;
      const half = len >> 1;
      for (let j = 0; j < half; j++) {
        const uRe = re[i + j];
        const uIm = im[i + j];
        const vRe = re[i + j + half] * wRe - im[i + j + half] * wIm;
        const vIm = re[i + j + half] * wIm + im[i + j + half] * wRe;
        re[i + j] = uRe + vRe;
        im[i + j] = uIm + vIm;
        re[i + j + half] = uRe - vRe;
        im[i + j + half] = uIm - vIm;
        const nextWRe = wRe * wlenRe - wIm * wlenIm;
        wIm = wRe * wlenIm + wIm * wlenRe;
        wRe = nextWRe;
      }
    }
  }

  const halfN = np2 >> 1;
  const results: FFTResultItem[] = [];
  for (let k = 0; k < halfN; k++) {
    const freq = (k * sampleRate) / np2;
    const mag = Math.hypot(re[k], im[k]);
    const period = freq > 0 ? 1 / freq : 0;
    results.push({ period, frequency: freq, magnitude: mag });
  }
  return results;
};
