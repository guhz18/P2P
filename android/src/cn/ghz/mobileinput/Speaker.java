package cn.ghz.mobileinput;

import android.media.*;
import android.os.SystemClock;
import java.nio.ByteBuffer;
import java.util.concurrent.*;

final class Speaker {

  volatile String channel = "stereo";
  volatile int delay,
    volume = 75;
  private volatile long skew;
  private volatile Thread thread;
  private final BlockingQueue<byte[]> queue = new ArrayBlockingQueue<>(14);

  void clock(long estimate, int rtt) {
    if (skew == 0 || Math.abs(estimate - skew) > 500) skew = estimate;
    else if (rtt < 60) skew += (estimate - skew) / 4;
  }

  void offer(byte[] bytes) {
    if (thread == null || bytes.length <= 8 || bytes.length % 4 != 0 || skew == 0) return;
    if (!queue.offer(bytes)) {
      queue.poll();
      queue.offer(bytes);
    }
  }

  void stop() {
    Thread t = thread;
    thread = null;
    if (t != null) t.interrupt();
    queue.clear();
  }

  void start(Runnable error) {
    stop();
    thread = new Thread(() -> play(error), "MobileInput-PCM");
    thread.start();
  }

  private void play(Runnable error) {
    AudioTrack track = null;
    try {
      int min = AudioTrack.getMinBufferSize(48000, AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_16BIT);
      track = new AudioTrack.Builder()
        .setAudioAttributes(new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).build())
        .setAudioFormat(
          new AudioFormat.Builder()
            .setSampleRate(48000)
            .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
            .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
            .build()
        )
        .setBufferSizeInBytes(Math.max(min, 48000))
        .setTransferMode(AudioTrack.MODE_STREAM)
        .build();
      long frames = 0;
      boolean playing = false;
      while (thread == Thread.currentThread()) {
        byte[] block = queue.take();
        long target = ByteBuffer.wrap(block).getLong() + delay - skew;
        long now = SystemClock.elapsedRealtime();
        long buffered = (frames - (track.getPlaybackHeadPosition() & 0xffffffffL)) / 48;
        long gap = target - now - buffered;
        if (gap < -70 || gap > 800) continue;
        if (gap > 24) {
          Thread.sleep(gap);
          if (thread != Thread.currentThread()) return;
        }
        boolean l = channel.equals("L"),
          r = channel.equals("R");
        if (l || r) for (int i = 8; i + 3 < block.length; i += 4) {
          int from = i + (l ? 0 : 2),
            to = i + (l ? 2 : 0);
          block[to] = block[from];
          block[to + 1] = block[from + 1];
        }
        track.setVolume(volume / 100f);
        if (!playing) {
          track.play();
          playing = true;
        }
        int skip = gap < -25 ? Math.min(block.length - 8, (int) (-gap * 192)) : 0;
        int n = track.write(block, 8 + skip, block.length - 8 - skip);
        if (n < 0) throw new IllegalStateException();
        frames += n / 4;
      }
    } catch (InterruptedException ignored) {} catch (RuntimeException e) {
      error.run();
    } finally {
      if (track != null) {
        track.pause();
        track.flush();
        track.release();
      }
    }
  }
}
