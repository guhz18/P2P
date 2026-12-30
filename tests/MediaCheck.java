package cn.ghz.mobileinput;

import java.io.*;
import java.util.*;
import java.awt.image.BufferedImage;
import javax.imageio.ImageIO;

// Two phone transports, live panel and a silent stream. No OS input is sent.
public class MediaCheck {
  static void expectAudio(Link link, String channel) throws Exception {
    ClientCheck.expect(link, "CHANNEL " + channel);
    Link.Frame frame = link.read();
    if (frame.kind != 'A' || frame.bytes.length != 7688) throw new AssertionError("Missing 40 ms PCM block");
  }

  public static void main(String[] args) throws Exception {
    BufferedReader next = new BufferedReader(new InputStreamReader(System.in));
    try (Link a = new Link(ClientCheck.image(new File(args[0])))) {
      a.connect("Test A");
      a.text("MODE audio");
      System.out.println("FIRST");
      next.readLine();
      try (Link b = new Link(ClientCheck.image(new File(args[1])))) {
        b.connect("Test B");
        b.text("MODE audio");
        System.out.println("SECOND");
        expectAudio(a, "L");
        expectAudio(b, "R");
        a.text("MODE field");
        b.text("MODE camera");
        ByteArrayOutputStream jpeg = new ByteArrayOutputStream();
        ImageIO.write(new BufferedImage(320, 180, BufferedImage.TYPE_INT_RGB), "JPEG", jpeg);
        for (int i = 0; i < 50; i++) {
          a.text("FIELD 7 1 2 9 0.1 0.2 0.3 21 22 " + (28 + Math.sin(i / 4.0)) + " -");
          b.write('J', jpeg.toByteArray());
          if (i == 1) System.out.println("MEDIA");
          if (next.ready()) break;
          Thread.sleep(95);
        }
      }
    }
    System.out.println("DONE");
  }
}
