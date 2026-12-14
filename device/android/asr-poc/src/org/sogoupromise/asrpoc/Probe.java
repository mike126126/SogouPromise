package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.os.SystemClock;
import android.util.Log;
import de.robv.android.xposed.IXposedHookLoadPackage;
import de.robv.android.xposed.XC_MethodHook;
import de.robv.android.xposed.XposedBridge;
import de.robv.android.xposed.callbacks.XC_LoadPackage;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.lang.reflect.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** One-shot benchmark only. No database, microphone, network, service or wake lock. */
public final class Probe implements IXposedHookLoadPackage {
    private static final String TAG = "SogouASRProbe";
    private static final String LAUNCHER = "com.sogou.iot.b1pro.launcher.Launcher";
    private static final String BF = "com.sogou.speech.butterfly.BFASRJNIInterface";
    private static final String CALLBACK = "com.sogou.speech.ssasr.Engine$Callback";
    private static final String MODEL = "/vendor/etc/sogou/model/zh/model/butterfly/model_CH.awb";
    private static final AtomicBoolean RUNNING = new AtomicBoolean();

    public Probe() {
        diagnostic("v0.3 entry constructed");
    }

    private static void diagnostic(String message) {
        String line = "SogouASRProbe " + message;
        Log.i(TAG, line);
        try {
            XposedBridge.class.getMethod("log", String.class).invoke(null, line);
        } catch (Throwable e) {
            Log.w(TAG, "LSPosed log unavailable", e);
        }
    }

    @Override public void handleLoadPackage(final XC_LoadPackage.LoadPackageParam p) {
        try {
            diagnostic("handleLoadPackage package=" + p.packageName + " process=" + p.processName);
            if (!("com.sogou.iot.dolphin.launcher".equals(p.packageName) ||
                  "com.sogou.iot.b1pro.launcher".equals(p.packageName))) return;
            if (!p.packageName.equals(p.processName)) {
                diagnostic("skipped secondary process"); return;
            }
            Class<?> launcher = Class.forName(LAUNCHER, false, p.classLoader);
            Method resume = null;
            for (Class<?> type = launcher; type != null && Activity.class.isAssignableFrom(type); type = type.getSuperclass()) {
                try { resume = type.getDeclaredMethod("onResume"); break; }
                catch (NoSuchMethodException ignored) {}
            }
            if (resume == null) throw new NoSuchMethodException("Launcher.onResume");
            XposedBridge.hookMethod(resume, new XC_MethodHook() {
                @Override protected void afterHookedMethod(MethodHookParam h) {
                    try {
                        Activity a = (Activity) h.thisObject;
                        if (!launcher.isInstance(a)) return;
                        File dir = new File(a.getFilesDir(), "sogoupromise-asr-poc");
                        if (!dir.isDirectory() && !dir.mkdir()) throw new IOException("Cannot create probe directory");
                        File marker = new File(dir, "ready-v03.txt");
                        try (FileOutputStream stream = new FileOutputStream(marker)) {
                            stream.write(("v0.3 pid=" + android.os.Process.myPid() + "\n").getBytes("UTF-8"));
                        }
                        diagnostic("launcher resumed; ready marker written");
                        File pending = new File(dir, "request.wav");
                        if (!pending.isFile() || !RUNNING.compareAndSet(false, true)) return;
                        File work = new File(dir, "working.wav");
                        if (work.exists() || !pending.renameTo(work)) {
                            RUNNING.set(false); diagnostic("request not claimed"); return;
                        }
                        Thread t = new Thread(() -> runProbe(p.classLoader, dir, work), "SogouASRProbe");
                        t.setPriority(Thread.MIN_PRIORITY);
                        t.start();
                    } catch (Throwable e) {
                        diagnostic("resume hook error: " + e);
                        Log.e(TAG, "Hook error", e);
                    }
                }
            });
            diagnostic("hook installed: " + resume.getDeclaringClass().getName() + ".onResume");
        } catch (Throwable e) {
            diagnostic("initialization failed: " + e);
            Log.e(TAG, "Initialization failed", e);
        }
    }

    private static void runProbe(ClassLoader cl, File dir, File work) {
        JSONObject report = new JSONObject();
        long began = SystemClock.elapsedRealtime();
        Object engine = null;
        Method stop = null, destroy = null;
        boolean started = false;
        boolean clean = true;
        try (Wav wav = new Wav(work)) {
            report.put("audio_ms", wav.samples * 1000L / 16000);
            if (!new File(MODEL).isFile()) throw new IOException("Chinese model missing");
            Class<?> c = Class.forName(BF, true, cl);
            Class<?> cb = Class.forName(CALLBACK, false, cl);
            Method init = c.getMethod("init", String.class);
            Method start = c.getMethod("start", String.class, cb);
            Method feed = c.getMethod("processSoundData", short[].class, int.class);
            stop = c.getMethod("stop");
            destroy = c.getMethod("destroy");
            final JSONArray events = new JSONArray();
            final Object lock = new Object();
            final JSONArray rawCallbacks = new JSONArray();
            final java.util.concurrent.atomic.AtomicLong lastCallback = new java.util.concurrent.atomic.AtomicLong(0);
            final AtomicBoolean inputEnded = new AtomicBoolean(false);
            final AtomicBoolean breakAfterInput = new AtomicBoolean(false);
            final AtomicBoolean anyBreak = new AtomicBoolean(false);
            final java.util.concurrent.atomic.AtomicReference<String> phase =
                new java.util.concurrent.atomic.AtomicReference<>("input");
            Object listener = Proxy.newProxyInstance(cl, new Class<?>[]{cb}, (proxy, method, args) -> {
                String name = method.getName();
                if ("hashCode".equals(name)) return System.identityHashCode(proxy);
                if ("equals".equals(name)) return proxy == args[0];
                if ("toString".equals(name)) return "SogouASRProbeCallback";
                if ("onAsrResult".equals(name) && args != null && args.length == 1) {
                    try {
                        String raw = String.valueOf(args[0]);
                        lastCallback.set(SystemClock.elapsedRealtime());
                        synchronized (lock) {
                            if (rawCallbacks.length() < 128) {
                                rawCallbacks.put(new JSONObject()
                                    .put("at_ms", SystemClock.elapsedRealtime()-began)
                                    .put("phase", phase.get()).put("json", raw));
                            }
                        }
                        JSONObject result = new JSONObject(raw);
                        JSONArray rows = result.optJSONArray("result");
                        if (rows != null) synchronized (lock) {
                            for (int i=0;i<rows.length();i++) {
                                JSONObject row = rows.optJSONObject(i);
                                if (row == null) continue;
                                String value = row.optString("text", "");
                                boolean done = row.optBoolean("isbreak", false)
                                    || row.optInt("isbreak", 0) == 1
                                    || "1".equals(row.optString("isbreak"));
                                if (events.length() < 512) events.put(new JSONObject()
                                    .put("text",value).put("break",done)
                                    .put("at_ms",SystemClock.elapsedRealtime()-began));
                                if (done) {
                                    anyBreak.set(true);
                                    if (inputEnded.get()) breakAfterInput.set(true);
                                }
                            }
                        }
                    } catch (Exception ignored) { Log.w(TAG, "Unrecognized callback format"); }
                }
                return null;
            });
            long mark = SystemClock.elapsedRealtime();
            engine = c.getDeclaredConstructor().newInstance();
            int initRc = (Integer)init.invoke(engine, new JSONObject().put("service","local")
                .put("lang","zh").put("local_butterfly_model_file_path",MODEL).toString());
            report.put("init_ms",SystemClock.elapsedRealtime()-mark).put("init_rc",initRc);
            if (initRc != 0) throw new IOException("init failed: "+initRc);
            mark = SystemClock.elapsedRealtime();
            int startRc = (Integer)start.invoke(engine, "{}",listener);
            report.put("start_rc",startRc).put("start_ms",SystemClock.elapsedRealtime()-mark);
            if (startRc != 0) throw new IOException("start failed: "+startRc);
            started = true;
            mark = SystemClock.elapsedRealtime();
            int seq = 0;
            JSONArray codes = new JSONArray();
            while (wav.remaining > 0) {
                short[] block = wav.read(3200);
                int rc = (Integer)feed.invoke(engine,block,++seq);
                if (rc != 0 && codes.length() < 20) codes.put(rc);
            }
            report.put("feed_ms",SystemClock.elapsedRealtime()-mark).put("blocks",seq)
                  .put("nonzero_feed_codes",codes);
            mark = SystemClock.elapsedRealtime();
            // Keep the same 3200-sample blocks for a comparable benchmark.
            phase.set("tail");
            report.put("tail_rc", (Integer)feed.invoke(engine,new short[16000],++seq));
            inputEnded.set(true);
            phase.set("end_packet");
            report.put("end_rc", (Integer)feed.invoke(engine,new short[1600],-1));
            long sentEnd = SystemClock.elapsedRealtime();
            phase.set("drain");
            // Bounded callback drain. Silence is not a final result.
            while (SystemClock.elapsedRealtime()-sentEnd < 2000) {
                long now = SystemClock.elapsedRealtime();
                if (now-sentEnd >= 250 && breakAfterInput.get() &&
                    now-lastCallback.get() >= 250) break;
                Thread.sleep(25);
            }
            report.put("drain_ms", SystemClock.elapsedRealtime()-sentEnd);
            // Observe any callbacks issued during stop, rather than snapshotting before stop.
            phase.set("stop");
            long stopAt = SystemClock.elapsedRealtime();
            try {
                stop.invoke(engine);
                started = false;
            } catch (Throwable e) {
                clean=false;
                throw e;
            }
            report.put("stop_ms",SystemClock.elapsedRealtime()-stopAt);
            phase.set("post_stop");
            long postStop=SystemClock.elapsedRealtime();
            while (SystemClock.elapsedRealtime()-postStop < 750) {
                long now=SystemClock.elapsedRealtime();
                if (now-postStop >= 250 && now-lastCallback.get() >= 250) break;
                Thread.sleep(25);
            }
            report.put("post_stop_ms",SystemClock.elapsedRealtime()-postStop);
            report.put("final_wait_ms",SystemClock.elapsedRealtime()-mark)
                  .put("break_seen",anyBreak.get())
                  .put("break_after_input",breakAfterInput.get());
            synchronized (lock) {
                report.put("events",new JSONArray(events.toString()))
                      .put("raw_callbacks",new JSONArray(rawCallbacks.toString()))
                      .put("raw_callbacks_capped",rawCallbacks.length()>=128);
                String latest="";
                for (int i=0;i<events.length();i++) {
                    JSONObject event=events.getJSONObject(i);
                    String value=event.optString("text","");
                    if (!value.isEmpty()) latest=value;
                }
                report.put("latest_candidate",latest);
                report.put("status",breakAfterInput.get() ? "break_observed_after_input" :
                    latest.isEmpty() ? "no_text" : "text_unconfirmed");
            }
        } catch (Throwable e) {
            try { report.put("status","error").put("error",e.toString()); } catch (Exception ignored) {}
            Log.e(TAG,"Benchmark failed",e);
        } finally {
            long mark = SystemClock.elapsedRealtime();
            if (started && stop != null) try { stop.invoke(engine); } catch (Throwable e) { clean=false; Log.e(TAG,"Stop failed",e); }
            if (engine != null && destroy != null) try { destroy.invoke(engine); } catch (Throwable e) { clean=false; Log.e(TAG,"Destroy failed",e); }
            try {
                report.put("cleanup_ok",clean).put("cleanup_ms",SystemClock.elapsedRealtime()-mark)
                      .put("total_ms",SystemClock.elapsedRealtime()-began);
                File tmp = new File(dir,"result.tmp");
                try (FileOutputStream out = new FileOutputStream(tmp)) {
                    out.write(report.toString(2).getBytes("UTF-8")); out.getFD().sync();
                }
                if (!tmp.renameTo(new File(dir,"result.json"))) throw new IOException("result rename failed");
                diagnostic("Benchmark finished: "+report.optString("status")+", ms="+report.optLong("total_ms"));
            } catch (Exception e) { Log.e(TAG,"Result write failed",e); }
            // Retain the input copy until the operator explicitly clears the private test directory.
            RUNNING.set(false);
        }
    }

    /** RIFF chunk parser: reject unknown formats instead of guessing or touching original recordings. */
    static final class Wav implements Closeable {
        final RandomAccessFile f;
        final long samples;
        long remaining;
        Wav(File path) throws IOException {
            f = new RandomAccessFile(path,"r");
            try {
                if (f.length() < 44 || f.length() > 2_000_000) throw new IOException("Invalid input size");
                if (!"RIFF".equals(four(f))) throw new IOException("Not RIFF");
                long limit = 8 + u32(f);
                if (limit > f.length() || !"WAVE".equals(four(f))) throw new IOException("Invalid WAVE");
                boolean format = false;
                long offset=-1, bytes=-1;
                while (f.getFilePointer()+8 <= limit) {
                    String id=four(f); long n=u32(f), pos=f.getFilePointer(), next=pos+n+(n&1);
                    if(next>limit) throw new IOException("Truncated chunk");
                    if ("fmt ".equals(id)) {
                        if(n<16 || format) throw new IOException("Invalid fmt");
                        int encoding=u16(f), channels=u16(f); long rate=u32(f), byteRate=u32(f);
                        int align=u16(f), bits=u16(f);
                        if(encoding!=1 || channels!=1 || rate!=16000 || byteRate!=32000 || align!=2 || bits!=16)
                            throw new IOException("Requires PCM16 mono 16000 Hz");
                        format=true;
                    } else if ("data".equals(id)) {
                        if(offset>=0) throw new IOException("Multiple data chunks");
                        offset=pos; bytes=n;
                    }
                    f.seek(next);
                }
                if(!format || offset<0 || bytes<2 || (bytes&1)!=0 || bytes>30L*32000)
                    throw new IOException("Requires nonempty audio <=30 seconds");
                f.seek(offset); samples=bytes/2; remaining=samples;
            } catch (IOException|RuntimeException e) { f.close(); throw e; }
        }
        short[] read(int max) throws IOException {
            int n=(int)Math.min(remaining,max); byte[] b=new byte[n*2]; f.readFully(b);
            short[] out=new short[n];
            for(int i=0;i<n;i++) out[i]=(short)((b[2*i]&255)|(b[2*i+1]<<8));
            remaining-=n; return out;
        }
        static String four(RandomAccessFile f)throws IOException {byte[] b=new byte[4];f.readFully(b);return new String(b,"US-ASCII");}
        static int u16(RandomAccessFile f)throws IOException{return f.readUnsignedByte()|(f.readUnsignedByte()<<8);}
        static long u32(RandomAccessFile f)throws IOException{return ((long)u16(f))|((long)u16(f)<<16);}
        @Override public void close() throws IOException {f.close();}
    }
}
