package de.lagzero.fernbedienung;

import android.app.Activity;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Bundle;
import android.view.HapticFeedbackConstants;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.HttpURLConnection;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.URL;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import org.json.JSONArray;
import org.json.JSONObject;

/** Die Oberflaeche ist assets/index.html. Diese Klasse macht nur, was eine Webseite nicht darf: Netz, Suche, Wecken, Vibration. */
public class Haupt extends Activity {
    private WebView web;
    private final ExecutorService netz = Executors.newCachedThreadPool();

    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        web = new WebView(this);
        web.setBackgroundColor(0xFF0A0B0E);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setTextZoom(100);
        web.setOverScrollMode(WebView.OVER_SCROLL_NEVER);
        web.setVerticalScrollBarEnabled(false);
        web.setOnLongClickListener(v -> true);
        web.setHapticFeedbackEnabled(true);
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                return true; // die App bleibt auf ihrer eigenen Seite
            }
        });
        web.addJavascriptInterface(new Bruecke(), "Tv");
        setContentView(web);
        web.loadUrl("file:///android_asset/index.html");
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
        js("window.wach&&wach(true)");
    }

    @Override
    protected void onPause() {
        js("window.wach&&wach(false)");
        web.onPause();
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        netz.shutdownNow();
        web.destroy();
        super.onDestroy();
    }

    @Override
    public void onBackPressed() {
        web.evaluateJavascript("window.zurueckTaste?zurueckTaste():false", r -> {
            if (!"true".equals(r)) finish();
        });
    }

    private void js(String s) {
        if (web != null) web.post(() -> web.evaluateJavascript(s, null));
    }

    private void antwort(int id, int code, String text) {
        js("antwort(" + id + "," + code + "," + JSONObject.quote(text == null ? "" : text) + ")");
    }

    private static List<InterfaceAddress> netze() {
        List<InterfaceAddress> l = new ArrayList<>();
        try {
            for (NetworkInterface n : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                if (!n.isUp() || n.isLoopback() || n.isPointToPoint() || n.getName().startsWith("rmnet")) continue;
                for (InterfaceAddress a : n.getInterfaceAddresses())
                    if (a.getAddress() instanceof Inet4Address && a.getAddress().isSiteLocalAddress()) l.add(a);
            }
        } catch (Exception e) {
            // kein Netz: leere Liste
        }
        return l;
    }

    private static String hole(String adresse, String schluessel, String daten, int ms) throws Exception {
        HttpURLConnection c = (HttpURLConnection) new URL(adresse).openConnection();
        c.setConnectTimeout(ms);
        c.setReadTimeout(Math.max(ms, 8000));
        c.setInstanceFollowRedirects(false);
        if (!schluessel.isEmpty()) c.setRequestProperty("X-Schluessel", schluessel);
        c.setRequestProperty("X-Koppeln", "1");
        if (daten != null) {
            c.setDoOutput(true);
            c.setRequestProperty("Content-Type", "application/json");
            c.getOutputStream().write(daten.getBytes("UTF-8"));
        }
        int code = c.getResponseCode();
        InputStream i = code < 400 ? c.getInputStream() : c.getErrorStream();
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        if (i != null) {
            byte[] p = new byte[8192];
            int n;
            while ((n = i.read(p)) > 0 && o.size() < 2000000) o.write(p, 0, n);
            i.close();
        }
        return code + "\n" + o.toString("UTF-8");
    }

    private class Bruecke {
        @JavascriptInterface
        public void ruf(int id, String adresse, String schluessel, String daten, int ms) {
            netz.execute(() -> {
                try {
                    String r = hole(adresse, schluessel, daten, ms);
                    int n = r.indexOf('\n');
                    antwort(id, Integer.parseInt(r.substring(0, n)), r.substring(n + 1));
                } catch (Exception e) {
                    antwort(id, 0, "");
                }
            });
        }

        /** Fragt im eigenen Netz jede Adresse, ob dort der LG Hub laeuft. */
        @JavascriptInterface
        public void suche(int id) {
            netz.execute(() -> {
                List<String> da = Collections.synchronizedList(new ArrayList<>());
                ExecutorService viele = Executors.newFixedThreadPool(48);
                Set<String> ziele = new LinkedHashSet<>();
                for (InterfaceAddress a : netze()) {
                    String ip = a.getAddress().getHostAddress();
                    String n = ip.substring(0, ip.lastIndexOf('.') + 1);
                    for (int i = 1; i < 255; i++) if (!ip.equals(n + i)) ziele.add(n + i);
                }
                for (String ip : ziele) viele.execute(() -> {
                    try {
                        String r = hole("http://" + ip + ":8780/lebt", "", null, 700);
                        if (r.startsWith("200\n") && new JSONObject(r.substring(4)).has("hub")) da.add(ip);
                    } catch (Exception e) {
                        // dort ist kein Fernseher
                    }
                });
                viele.shutdown();
                try {
                    viele.awaitTermination(15, TimeUnit.SECONDS);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                antwort(id, ziele.isEmpty() ? 0 : 200, new JSONArray(new ArrayList<>(da)).toString());
            });
        }

        @JavascriptInterface
        public void wecke(String macs) {
            netz.execute(() -> {
                try (DatagramSocket s = new DatagramSocket()) {
                    s.setBroadcast(true);
                    for (String mac : macs.split(",")) {
                        String[] t = mac.split(":");
                        if (t.length != 6) continue;
                        byte[] p = new byte[102];
                        for (int i = 0; i < 6; i++) p[i] = (byte) 0xff;
                        for (int i = 6; i < 102; i++) p[i] = (byte) Integer.parseInt(t[i % 6], 16);
                        for (InterfaceAddress a : netze()) {
                            InetAddress z = a.getBroadcast();
                            if (z == null) continue;
                            for (int i = 0; i < 4; i++) s.send(new DatagramPacket(p, p.length, z, 9));
                        }
                    }
                } catch (Exception e) {
                    // die Oberflaeche merkt selbst, ob der Fernseher angeht
                }
            });
        }

        @JavascriptInterface
        public void tipp() {
            runOnUiThread(() -> web.performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY));
        }

        private SharedPreferences ablage() {
            return getSharedPreferences("app", Context.MODE_PRIVATE);
        }

        @JavascriptInterface
        public String lies() {
            return ablage().getString("k", "{}");
        }

        @JavascriptInterface
        public void merke(String k) {
            ablage().edit().putString("k", k).apply();
        }
    }
}
