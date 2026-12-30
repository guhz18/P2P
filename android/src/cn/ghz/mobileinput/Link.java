package cn.ghz.mobileinput;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.cert.*;
import java.util.Base64;
import java.util.regex.*;
import javax.net.ssl.*;

// Native TLS socket. Pairing trusts only the exact certificate in the scanned QR.
final class Link implements Closeable {

  static final Pattern QR = Pattern.compile(
    "mobileinput://([0-9.]{7,15}):([0-9]{1,5})/([A-Za-z0-9_-]{24})#([A-Za-z0-9_-]{43})"
  );
  final String host, token;
  final int port;
  final byte[] pin;
  private final Socket raw = new Socket();
  private DataInputStream in;
  private DataOutputStream out;

  Link(String qr) throws Exception {
    Matcher m = QR.matcher(qr);
    if (!m.matches()) throw new IOException("二维码无效");
    host = m.group(1);
    String[] octets = host.split("\\.", -1);
    if (octets.length != 4) throw new IOException();
    for (String o : octets) if (o.length() > 3 || Integer.parseInt(o) > 255) throw new IOException();
    port = Integer.parseInt(m.group(2));
    if (!InetAddress.getByName(host).isSiteLocalAddress() || port < 1 || port > 65535) throw new IOException(
      "仅支持局域网"
    );
    token = m.group(3);
    pin = Base64.getUrlDecoder().decode(m.group(4));
  }

  void connect(String model) throws Exception {
    SSLContext tls = SSLContext.getInstance("TLS");
    tls.init(
      null,
      new TrustManager[] {
        new X509TrustManager() {
          public X509Certificate[] getAcceptedIssuers() {
            return new X509Certificate[0];
          }

          public void checkClientTrusted(X509Certificate[] c, String a) throws CertificateException {
            throw new CertificateException();
          }

          public void checkServerTrusted(X509Certificate[] c, String a) throws CertificateException {
            try {
              if (
                c == null ||
                c.length == 0 ||
                !MessageDigest.isEqual(pin, MessageDigest.getInstance("SHA-256").digest(c[0].getEncoded()))
              ) throw new CertificateException("电脑证书与二维码不一致");
            } catch (NoSuchAlgorithmException e) {
              throw new CertificateException(e);
            }
          }
        },
      },
      null
    );
    raw.connect(new InetSocketAddress(host, port), 4000);
    raw.setTcpNoDelay(true);
    raw.setSoTimeout(5500);
    SSLSocket socket = (SSLSocket) tls.getSocketFactory().createSocket(raw, host, port, true);
    socket.setSoTimeout(5500);
    socket.startHandshake();
    in = new DataInputStream(new BufferedInputStream(socket.getInputStream()));
    out = new DataOutputStream(new BufferedOutputStream(socket.getOutputStream()));
    text("MOBILEINPUT/1 " + token + " " + model);
    Frame first = read();
    if (first.kind != 'T' || !"OK".equals(first.text())) throw new IOException("配对码已失效");
    socket.setSoTimeout(9000);
  }

  static final class Frame {

    final int kind;
    final byte[] bytes;

    Frame(int k, byte[] b) {
      kind = k;
      bytes = b;
    }

    String text() {
      return new String(bytes, StandardCharsets.UTF_8);
    }
  }

  Frame read() throws IOException {
    int kind = in.readUnsignedByte(),
      n = in.readInt();
    if (n < 0 || n > 32768) throw new IOException("数据过长");
    byte[] b = new byte[n];
    in.readFully(b);
    return new Frame(kind, b);
  }

  synchronized void write(int kind, byte[] data) throws IOException {
    out.writeByte(kind);
    out.writeInt(data.length);
    out.write(data);
    out.flush();
  }

  void text(String s) throws IOException {
    write('T', s.getBytes(StandardCharsets.UTF_8));
  }

  public void close() {
    try {
      raw.close();
    } catch (IOException ignored) {}
  }
}
