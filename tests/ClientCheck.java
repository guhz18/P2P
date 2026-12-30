package cn.ghz.mobileinput;

import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.awt.image.BufferedImage;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import javax.imageio.ImageIO;

public class ClientCheck {

  static String image(File file) throws Exception {
    BufferedImage image = ImageIO.read(file);
    int w = image.getWidth(),
      h = image.getHeight();
    byte[] pixels = new byte[w * h];
    for (int y = 0; y < h; y++) for (int x = 0; x < w; x++) pixels[y * w + x] = (byte) (image.getRGB(x, y) & 255);
    PlanarYUVLuminanceSource source = new PlanarYUVLuminanceSource(pixels, w, h, 0, 0, w, h, false);
    return new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(source))).getText();
  }

  static void expect(Link link, String msg) throws Exception {
    String got = link.read().text();
    if (!got.startsWith(msg)) throw new AssertionError(got);
  }

  public static void main(String[] args) throws Exception {
    String qr = image(new File(args[0]));
    if (args.length > 1) {
      if (!Link.QR.matcher(qr).matches()) throw new AssertionError("QR");
      System.out.println("ZXing decoded rendered screen QR");
      return;
    }
    int p = qr.indexOf('#') + 1;
    String bad = qr.substring(0, p) + (qr.charAt(p) == 'A' ? 'B' : 'A') + qr.substring(p + 1);
    try (Link link = new Link(bad)) {
      try {
        link.connect("Pin");
        throw new AssertionError("Bad pin accepted");
      } catch (javax.net.ssl.SSLException expected) {}
    }
    try (Link link = new Link(qr)) {
      link.connect("集成测试");
      link.text("MODE text");
      for (String s : new String[] { "语音输入", "语音输好啦🙂\n第二行" }) {
        link.text(
          "TEXT " + Base64.getUrlEncoder().withoutPadding().encodeToString(s.getBytes(StandardCharsets.UTF_8))
        );
        expect(link, "TEXT OK");
      }
      link.text("MODE pad");
      expect(link, "OUTPUT keys");
      link.text("HOLD 16 55 32");
      link.text("SYNC 1 -1");
      expect(link, "CLOCK 1 ");
      try (Link duplicate = new Link(qr)) {
        try {
          duplicate.connect("test");
          throw new AssertionError("replay");
        } catch (java.io.IOException expected) {}
      }
    }
    System.out.println(
      "ZXing, TLS pinning, Android binary frames, Chinese revisions, pad, clock, token replay OK"
    );
  }
}
