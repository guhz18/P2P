// 40 ms blocks, interleaved signed little-endian 48 kHz stereo.
class StereoTap extends AudioWorkletProcessor {
  constructor() {
    super();
    this.data = new Int16Array(3840);
    this.index = 0;
    this.peak = 0;
  }
  process(inputs) {
    const ch = inputs[0];
    if (!ch.length) return true;
    for (let i = 0; i < ch[0].length; i++) {
      for (let k = 0; k < 2; k++) {
        const v = Math.max(-1, Math.min(1, ch[k % ch.length][i]));
        this.data[this.index++] = Math.round(v * 32767);
        this.peak = Math.max(this.peak, Math.abs(v));
      }
      if (this.index === 3840) {
        this.port.postMessage(
          { pcm: this.data, time: currentTime + (i + 1) / sampleRate - 0.04, peak: this.peak },
          [this.data.buffer],
        );
        this.data = new Int16Array(3840);
        this.index = 0;
        this.peak = 0;
      }
    }
    return true;
  }
}
registerProcessor('stereo-tap', StereoTap);
