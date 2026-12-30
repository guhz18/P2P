package cn.ghz.mobileinput;

import android.app.Activity;
import android.graphics.*;
import android.hardware.Camera;
import android.os.SystemClock;
import android.view.TextureView;
import java.io.ByteArrayOutputStream;
import java.util.concurrent.*;
import java.util.function.Consumer;

@SuppressWarnings("deprecation")
final class CameraFeed implements TextureView.SurfaceTextureListener {

  final TextureView surface;
  private final Activity activity;
  private final Consumer<byte[]> send;
  private final Runnable failed;
  private final ExecutorService encoder = Executors.newSingleThreadExecutor();
  private Camera camera;
  private boolean wanted, front, busy;
  private long last;

  CameraFeed(Activity a, Consumer<byte[]> callback, Runnable fail) {
    activity = a;
    send = callback;
    failed = fail;
    surface = new TextureView(a);
    surface.setSurfaceTextureListener(this);
  }

  void stop() {
    wanted = false;
    if (camera != null) {
      try {
        camera.setPreviewCallback(null);
        camera.stopPreview();
      } catch (Exception ignored) {}
      camera.release();
      camera = null;
    }
  }

  void destroy() {
    stop();
    encoder.shutdownNow();
  }

  void start(boolean selfie) {
    stop();
    wanted = true;
    front = selfie;
    if (!surface.isAvailable()) return;
    try {
      int id = -1;
      Camera.CameraInfo info = new Camera.CameraInfo();
      for (int i = 0; i < Camera.getNumberOfCameras(); i++) {
        Camera.getCameraInfo(i, info);
        if ((info.facing == Camera.CameraInfo.CAMERA_FACING_FRONT) == front) {
          id = i;
          break;
        }
      }
      if (id < 0) throw new IllegalStateException();
      camera = Camera.open(id);
      Camera.Parameters p = camera.getParameters();
      Camera.Size best = null;
      for (Camera.Size s : p.getSupportedPreviewSizes()) {
        if (s.width <= 960 && (best == null || s.width * s.height > best.width * best.height)) best = s;
      }
      if (best != null) p.setPreviewSize(best.width, best.height);
      p.setPreviewFormat(ImageFormat.NV21);
      if (p.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO)) p.setFocusMode(
        Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO
      );
      camera.setParameters(p);
      camera.setPreviewTexture(surface.getSurfaceTexture());
      Camera.Size size = camera.getParameters().getPreviewSize();
      int angle =
        (info.orientation + 360 - activity.getWindowManager().getDefaultDisplay().getRotation() * 90) % 360;
      camera.setPreviewCallback((data, cam) -> {
        long now = SystemClock.elapsedRealtime();
        if (data == null || busy || cam != camera || now - last < 75) return;
        busy = true;
        last = now;
        encoder.execute(() -> {
          byte[] frame = encode(data, size.width, size.height, angle);
          activity.runOnUiThread(() -> {
            busy = false;
            if (camera == cam && frame != null) send.accept(frame);
          });
        });
      });
      camera.startPreview();
    } catch (Exception e) {
      stop();
      failed.run();
    }
  }

  // Rotate luminance, then interleaved VU pairs, without allocating a full RGB bitmap.
  static byte[] encode(byte[] data, int w, int h, int angle) {
    try {
      if (angle != 0) {
        byte[] rotated = new byte[data.length];
        for (int plane = 0; plane < 2; plane++) {
          int step = 1 + plane,
            width = w / step,
            height = h / step,
            base = plane * w * h;
          for (int y = 0; y < height; y++) for (int x = 0; x < width; x++) {
            int a = base + (y * width + x) * step;
            int dest = angle == 90
              ? x * height + height - 1 - y
              : angle == 270
                ? (width - 1 - x) * height + y
                : width * height - 1 - y * width - x;
            int b = base + dest * step;
            rotated[b] = data[a];
            if (plane == 1) rotated[b + 1] = data[a + 1];
          }
        }
        data = rotated;
        if (angle != 180) {
          int temp = w;
          w = h;
          h = temp;
        }
      }
      ByteArrayOutputStream bytes = new ByteArrayOutputStream();
      new YuvImage(data, ImageFormat.NV21, w, h, null).compressToJpeg(new Rect(0, 0, w, h), 70, bytes);
      return bytes.size() <= 524288 ? bytes.toByteArray() : null;
    } catch (RuntimeException e) {
      return null;
    }
  }

  public void onSurfaceTextureAvailable(SurfaceTexture t, int w, int h) {
    if (wanted) start(front);
  }

  public boolean onSurfaceTextureDestroyed(SurfaceTexture t) {
    stop();
    return true;
  }

  public void onSurfaceTextureSizeChanged(SurfaceTexture t, int w, int h) {}

  public void onSurfaceTextureUpdated(SurfaceTexture t) {}
}
