package cn.ghz.mobileinput;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageManager;
import android.hardware.*;
import android.os.*;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import java.io.*;
import java.util.*;
import java.util.concurrent.*;
import org.json.JSONObject;

@SuppressWarnings("deprecation")
public final class MainActivity extends Activity implements SensorEventListener {

  private WebView web;
  private SensorManager sensors;
  private Vibrator vibrator;
  private CameraFeed camera;
  private final Handler ui = new Handler(Looper.getMainLooper());
  private final Speaker speaker = new Speaker();
  private final ExecutorService network = Executors.newCachedThreadPool();
  private volatile Session session;
  private boolean foreground, paused, finished;
  private String mode = "home";
  private final float[] values = new float[9];
  private int caps;
  private String hall = "-";
  private long lastSample;
  private boolean tactile = true;

  public void onCreate(Bundle state) {
    super.onCreate(state);
    sensors = (SensorManager) getSystemService(SENSOR_SERVICE);
    vibrator = (Vibrator) getSystemService(VIBRATOR_SERVICE);
    web = new WebView(this);
    web.setBackgroundColor(0xff090d17);
    WebSettings s = web.getSettings();
    s.setJavaScriptEnabled(true);
    s.setAllowFileAccess(false);
    s.setAllowContentAccess(false);

    s.setDomStorageEnabled(true);
    web.setOverScrollMode(View.OVER_SCROLL_NEVER);
    web.setWebViewClient(
      new WebViewClient() {
        @Override
        public boolean shouldOverrideUrlLoading(WebView w, WebResourceRequest r) {
          return true;
        }

        @Override
        public WebResourceResponse shouldInterceptRequest(WebView w, WebResourceRequest r) {
          String path = r.getUrl().toString();
          if (path.matches("https://app[.]local/(phone[.]html|phone[.]js|shared[.]js|ui[.]css|mark[.]svg)")) {
            String mime = path.endsWith(".html")
              ? "text/html"
              : path.endsWith(".js")
                ? "text/javascript"
                : path.endsWith(".css")
                  ? "text/css"
                  : "image/svg+xml";
            try {
              return new WebResourceResponse(mime, "UTF-8", getAssets().open(r.getUrl().getLastPathSegment()));
            } catch (IOException ignored) {}
          }
          return new WebResourceResponse("text/plain", "UTF-8", null);
        }
      }
    );
    web.addJavascriptInterface(new Phone(), "Phone");
    FrameLayout root = new FrameLayout(this);
    camera = new CameraFeed(
      this,
      data -> {
        if (!foreground || !"camera".equals(mode) || session == null) return;
        session.jpeg = data;
        emit("frame", android.util.Base64.encodeToString(data, android.util.Base64.NO_WRAP));
      },
      () -> emit("notice", "相机启动失败，请检查是否被其他应用占用")
    );
    root.addView(camera.surface, new FrameLayout.LayoutParams(2, 2));
    root.addView(web, new FrameLayout.LayoutParams(-1, -1));
    setContentView(root);
    web.loadUrl("https://app.local/phone.html");
  }

  private void emit(String kind, String value) {
    if (!finished) web.evaluateJavascript(
      "window.receive && receive(" + JSONObject.quote(kind) + "," + JSONObject.quote(value) + ")",
      null
    );
  }

  private void buzz(int ms, int power) {
    if (!foreground || paused || !tactile || !vibrator.hasVibrator()) return;
    if (power <= 0 || ms <= 0) {
      vibrator.cancel();
      return;
    }
    try {
      vibrator.vibrate(VibrationEffect.createOneShot(Math.min(ms, 1000), Math.min(power, 255)));
    } catch (RuntimeException ignored) {}
  }

  private void send(String command) {
    Session s = session;
    if (s != null && s.ready && !s.out.offer(command)) s.link.close();
  }

  private void disconnect(String message) {
    Session s = session;
    session = null;
    if (s != null) s.link.close();
    paused = false;
    switchMode("home");
    emit("offline", message);
  }

  private void switchMode(String next) {
    if (!foreground || paused || session == null) next = "home";
    mode = next;
    sensors.unregisterListener(this);
    caps = 0;
    hall = "-";
    Arrays.fill(values, 0);
    camera.stop();
    speaker.stop();
    vibrator.cancel();
    if (session != null) session.jpeg = null;
    boolean game = next.equals("pad") || next.equals("wheel");
    setRequestedOrientation(
      game ? ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE : ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
    );
    if (next.equals("home")) getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    else getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    send("MODE " + next);
    if (game || next.equals("field")) {
      int[] types = { Sensor.TYPE_ACCELEROMETER, Sensor.TYPE_GYROSCOPE, Sensor.TYPE_MAGNETIC_FIELD };
      for (int i = 0; i < (game ? 2 : 3); i++) {
        Sensor sensor = sensors.getDefaultSensor(types[i]);
        if (sensor != null) sensors.registerListener(this, sensor, SensorManager.SENSOR_DELAY_GAME);
      }
      if (!game) for (Sensor sensor : sensors.getSensorList(Sensor.TYPE_ALL)) {
        String name = (sensor.getName() + " " + sensor.getStringType()).toLowerCase(Locale.ROOT);
        if (name.contains("hall") || name.contains("霍尔")) {
          try {
            sensors.registerListener(this, sensor, SensorManager.SENSOR_DELAY_NORMAL);
          } catch (RuntimeException ignored) {}
          break;
        }
      }
    }
    if (next.equals("audio")) speaker.start(() -> ui.post(() -> emit("notice", "音频设备启动失败")));
    if (next.equals("camera")) camera.start(false);
  }

  public void onAccuracyChanged(Sensor s, int a) {}

  public void onSensorChanged(SensorEvent e) {
    int index;
    switch (e.sensor.getType()) {
      case Sensor.TYPE_ACCELEROMETER:
        index = 0;
        break;
      case Sensor.TYPE_GYROSCOPE:
        index = 1;
        break;
      case Sensor.TYPE_MAGNETIC_FIELD:
        index = 2;
        break;
      default:
        index = 3;
        break;
    }
    caps |= 1 << index;
    if (index < 3) System.arraycopy(e.values, 0, values, 3 * index, Math.min(3, e.values.length));
    else hall = Float.toString(e.values[0]);
    long now = SystemClock.elapsedRealtime();
    boolean field = mode.equals("field");
    if (now - lastSample < (field ? 50 : 22)) return;
    lastSample = now;
    StringBuilder b = new StringBuilder().append(caps);
    for (float v : values) b.append(' ').append(v);
    b.append(' ').append(hall);
    emit("sample", b.toString());
    if (field) send("FIELD " + b);
  }

  public final class Phone {

    @JavascriptInterface
    public void scan() {
      ui.post(() -> {
        if (!foreground || session != null) return;
        if (
          checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED
        ) requestPermissions(new String[] { Manifest.permission.CAMERA }, 7);
        else startActivityForResult(new Intent(MainActivity.this, ScanActivity.class), 8);
      });
    }

    @JavascriptInterface
    public void disconnect() {
      ui.post(() -> MainActivity.this.disconnect("已断开连接"));
    }

    @JavascriptInterface
    public void mode(String next) {
      ui.post(() -> {
        if (next.matches("home|pad|wheel|field|camera|text|touch|audio")) switchMode(next);
      });
    }

    @JavascriptInterface
    public void send(String cmd) {
      ui.post(() -> {
        if (
          foreground && !paused && cmd.matches("(TEXT|SEND|NEW|HOLD|MOVE|CHANNEL)( .*|)")
        ) MainActivity.this.send(cmd);
      });
    }

    @JavascriptInterface
    public void haptic(int ms, int strength) {
      ui.post(() -> buzz(ms, strength));
    }

    @JavascriptInterface
    public void vibration(boolean on) {
      ui.post(() -> {
        tactile = on;
        if (!on) vibrator.cancel();
      });
    }

    @JavascriptInterface
    public void camera(boolean front) {
      ui.post(() -> {
        if (foreground && mode.equals("camera")) camera.start(front);
      });
    }

    @JavascriptInterface
    public void audio(String channel, int offset, int volume) {
      speaker.channel = channel;
      speaker.delay = Math.max(-180, Math.min(offset, 250));
      speaker.volume = Math.max(0, Math.min(volume, 100));
    }
  }

  public void onRequestPermissionsResult(int req, String[] names, int[] results) {
    if (req == 7 && results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED) startActivityForResult(
      new Intent(this, ScanActivity.class),
      8
    );
    else emit("notice", "扫码需要相机权限，请在设置中允许");
  }

  protected void onActivityResult(int request, int result, Intent i) {
    super.onActivityResult(request, result, i);
    if (request != 8 || result != RESULT_OK || i == null) return;
    try {
      session = new Session(new Link(i.getStringExtra("pair")));
      emit("notice", "正在校验证书并连接…");
      network.execute(session);
    } catch (Exception e) {
      disconnect("无效的局域网配对码");
    }
  }

  private final class Session implements Runnable {

    final Link link;
    final BlockingQueue<String> out = new ArrayBlockingQueue<>(48);
    volatile byte[] jpeg;
    volatile boolean ready;
    volatile int ping = -1;
    long lastAudio;

    Session(Link l) {
      link = l;
    }

    void writer() {
      try {
        long next = 0;
        while (session == this) {
          long now = SystemClock.elapsedRealtime();
          if (now >= next) {
            link.text("SYNC " + now + " " + ping);
            next = now + (ping < 0 ? 300 : 1800);
          }
          String s = out.poll(15, TimeUnit.MILLISECONDS);
          if (s != null) link.text(s);
          byte[] frame = jpeg;
          if (frame != null && out.isEmpty()) {
            jpeg = null;
            link.write('J', frame);
          }
        }
      } catch (Exception e) {
        link.close();
      }
    }

    public void run() {
      try {
        link.connect(Build.MODEL);
        if (session != this) return;
        ready = true;
        ui.post(() -> {
          if (session == this) emit("online", link.host);
        });
        network.execute(this::writer);
        while (session == this) {
          Link.Frame frame = link.read();
          if (frame.kind == 'A') {
            speaker.offer(frame.bytes);
            long now = SystemClock.elapsedRealtime();
            if (now - lastAudio > 260) {
              lastAudio = now;
              ui.post(() -> {
                if (session == this) emit("audio", "");
              });
            }
            continue;
          }
          String msg = frame.text();
          if (msg.startsWith("CLOCK ")) {
            String[] pieces = msg.split(" ");
            long now = SystemClock.elapsedRealtime();
            ping = (int) Math.min(9999, now - Long.parseLong(pieces[1]));
            speaker.clock(Long.parseLong(pieces[2]) - now + ping / 2, ping);
            ui.post(() -> {
              if (session == this) emit("ping", "" + ping);
            });
          } else ui.post(() -> {
            if (session != this) return;
            if (msg.equals("PAUSED")) {
              paused = true;
              switchMode("home");
            }
            if (msg.equals("RESUMED")) paused = false;
            if (msg.startsWith("BUZZ ")) {
              String[] args = msg.split(" ");
              buzz(Integer.parseInt(args[1]), Integer.parseInt(args[2]));
            }
            if (msg.startsWith("CHANNEL ")) speaker.channel = msg.substring(8);
            emit("message", msg);
          });
        }
      } catch (Exception e) {
        ui.post(() -> {
          if (session == this) disconnect(
            ready ? "连接已断开，请重新扫码" : "无法连接，请检查同一 WiFi、二维码或防火墙"
          );
        });
      } finally {
        link.close();
      }
    }
  }

  public void onBackPressed() {
    if (!mode.equals("home")) emit("back", "");
    else super.onBackPressed();
  }

  protected void onResume() {
    super.onResume();
    foreground = true;
    web.onResume();
  }

  protected void onPause() {
    foreground = false;
    switchMode("home");
    emit("back", "");
    web.onPause();
    super.onPause();
  }

  protected void onDestroy() {
    finished = true;
    disconnect("");
    network.shutdownNow();
    camera.destroy();
    web.destroy();
    super.onDestroy();
  }
}
