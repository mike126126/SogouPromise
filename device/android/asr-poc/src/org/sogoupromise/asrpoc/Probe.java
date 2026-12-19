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

/** Experimental local ASR queue; no original database, microphone or network writes. */
public final class Probe implements IXposedHookLoadPackage {
    private static final String TAG = "SogouASRProbe";
    private static final String LAUNCHER = "com.sogou.iot.b1pro.launcher.Launcher";
    private static final String BF = "com.sogou.speech.butterfly.BFASRJNIInterface";
    private static final String CALLBACK = "com.sogou.speech.ssasr.Engine$Callback";
    private static final String MODEL = "/vendor/etc/sogou/model/zh/model/butterfly/model_CH.awb";
    private static final AtomicBoolean RUNNING = new AtomicBoolean();
    private static final AtomicBoolean READY_WRITTEN = new AtomicBoolean();
    private static volatile boolean unsafeEngine=false;
    private static volatile boolean powerDeferred=false;
    // One exclusive Butterfly lease across live captions and saved-file ASR.
    static boolean acquireLiveEngine(){return !unsafeEngine&&PowerPolicy.allowed()&&RUNNING.compareAndSet(false,true);}
    static void releaseLiveEngine(boolean clean){if(!clean)unsafeEngine=true;RUNNING.set(false);AutoDispatch.idle();}
    private static void startQueue(ClassLoader cl,android.content.Context app,File queue){
        if(unsafeEngine||!RUNNING.compareAndSet(false,true))return;
        powerDeferred=false;
        Thread worker=new Thread(()->{
            try{runQueue(cl,app,queue);}
            catch(Throwable e){diagnostic("Queue halted: "+e);}
            finally{
                RUNNING.set(false);
                if(powerDeferred&&PowerPolicy.allowed()&&!unsafeEngine)startQueue(cl,app,queue);
                AutoDispatch.idle();
            }
        },"SogouASRQueue");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }

    private static boolean startSelected(ClassLoader cl,Activity activity,HistoryImport.Entry entry){
        return startAgentWork(cl,activity.getApplicationContext(),entry);
    }
    private static RecordingGuard guardFor(android.content.Context app)throws Exception{
        RecordingGuard g=new RecordingGuard((android.media.AudioManager)app.getSystemService(android.content.Context.AUDIO_SERVICE),app.getPackageName());
        g.discover();g.check();return g;
    }
    private static boolean startAgentWork(ClassLoader cl,android.content.Context app,HistoryImport.Entry selected){
        File queue=new File(app.getFilesDir(),"sogoupromise-asr-poc/queue-v11");
        if(unsafeEngine||!queue.isDirectory()||!PowerPolicy.allowed()||!RUNNING.compareAndSet(false,true))return false;
        powerDeferred=false;
        Thread worker=new Thread(()->{
            try{
                java.util.LinkedHashMap<String,HistoryImport.Entry> work=new java.util.LinkedHashMap<>();
                if(selected!=null){
                    AutoDispatch.offer(selected);work.put(selected.id,selected);
                }
                RecordingGuard guard=guardFor(app);
                if(selected==null){
                    try{CloudSpool.baselineAuto(app,guard::check);}catch(Exception deferred){diagnostic("Automatic sync baseline deferred");}
                    JSONObject state=AgentProbe.request(new JSONObject().put("op","status"));
                    // Reconcile durable pending manual and automatic jobs, even after OEM restart.
                    for(HistoryImport.Entry e:HistoryImport.catalog(app)){
                        try{
                            JSONObject t=AutoDispatch.find(state,e);
                            if(t!=null&&"pending_local".equals(t.optString("state")))work.put(e.id,e);
                        }catch(Exception conflict){diagnostic("Agent task identity conflict; not scheduled");}
                    }
                    for(HistoryImport.Entry e:AutoDispatch.candidates(app,guard::check)){
                        try{
                            JSONObject t=AutoDispatch.find(state,e);
                            if(t==null){guard.check();t=AutoDispatch.offer(e);}
                            if("pending_local".equals(t.optString("state")))work.put(e.id,e);
                        }catch(Exception conflict){diagnostic("Auto offer rejected: "+conflict.getMessage());AutoDispatch.report(app,"offer_error",work.size());}
                    }
                }
                int count=0;boolean retry=false;
                for(HistoryImport.Entry e:work.values()){
                    if(unsafeEngine)break;
                    if(count++>=5){AutoDispatch.schedule(6000);break;}
                    JSONObject t=AutoDispatch.find(AgentProbe.request(new JSONObject().put("op","status")),e);
                    if(t==null||!"pending_local".equals(t.optString("state")))continue;
                    File job=HistoryImport.associated(queue,e);
                    if(job==null){
                        guard.check();
                        PowerPolicy.Lease power=new PowerPolicy.Lease(app);
                        try{
                            HistoryImport.submit(app,queue,java.util.Collections.singletonList(e.id),e,()->{guard.check();power.check();});
                        }finally{
                            if(!power.release()){unsafeEngine=true;throw new IOException("Import wake lock release failed");}
                        }
                        job=HistoryImport.associated(queue,e);
                        if(job==null){
                            JSONObject report=HistoryImport.readJson(new File(queue,"history-v15-last-submit.json"));
                            JSONArray rows=report==null?null:report.optJSONArray("records");
                            boolean duplicate=false;
                            if(rows!=null)for(int i=0;i<rows.length();i++){
                                JSONObject row=rows.getJSONObject(i);
                                if(e.id.equals(row.optString("session_id"))&&"duplicate_audio".equals(row.optString("status")))duplicate=true;
                            }
                            if(duplicate)AutoDispatch.result(e,"duplicate_audio");
                            else {retry=true;diagnostic("Recording import deferred; durable agent offer retained");}
                            continue;
                        }
                    }
                    JSONObject result=HistoryImport.readJson(new File(job,"result.json"));
                    if(result==null){
                        guard.check();runQueue(cl,app,queue);
                        job=HistoryImport.associated(queue,e);
                        result=job==null?null:HistoryImport.readJson(new File(job,"result.json"));
                    }
                    if(result!=null){
                        String phase="all_segments_confirmed".equals(result.optString("status"))?"local_done":"local_failed";
                        AutoDispatch.result(e,phase);
                    }else {retry=true;if(powerDeferred||unsafeEngine)break;}
                }
                if(selected==null&&!unsafeEngine&&!powerDeferred&&PowerPolicy.allowed()){
                    boolean cloudPending=false;
                    if(CloudSpool.enabled()){
                        PowerPolicy.Lease power=new PowerPolicy.Lease(app);
                        try{cloudPending=CloudSpool.reconcileAuto(app,queue,()->{guard.check();power.check();});
                            if(!cloudPending)cloudPending=NativeRecordingImages.reconcile(app,()->{guard.check();power.check();});
                            if(!cloudPending)cloudPending=NativeAudioCompanion.reconcile(app,()->{guard.check();power.check();});}
                        catch(Exception deferred){diagnostic("Automatic spool deferred: "+deferred.getClass().getSimpleName());cloudPending=true;}
                        finally{if(!power.release()){unsafeEngine=true;throw new IOException("Spool wake lock release failed");}}
                        try{if(CloudUpload.attemptAuto(app,guard::check))cloudPending=true;}
                        catch(Exception deferred){diagnostic("Automatic upload deferred: "+deferred.getClass().getSimpleName());cloudPending=true;}
                    }
                    AutoDispatch.cloudRetry(cloudPending&&!unsafeEngine);
                }
                if(retry&&!unsafeEngine)AutoDispatch.retry();
            }catch(Throwable e){
                diagnostic("Agent dispatch deferred: "+e);
                if(!unsafeEngine)AutoDispatch.retry();
            }finally{
                RUNNING.set(false);
                if(powerDeferred&&PowerPolicy.allowed()&&!unsafeEngine)startQueue(cl,app,queue);
                AutoDispatch.idle();
            }
        },"SogouAgentDispatch");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();return true;
    }

    public Probe() {
        diagnostic("v0.19.7 entry constructed");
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
                        OemRecordingState.attach(a);
                        BlockDiagnostics.attach(a.getApplicationContext());
                        File dir = new File(a.getFilesDir(), "sogoupromise-asr-poc");
                        if (!dir.isDirectory() && !dir.mkdir()) throw new IOException("Cannot create probe directory");
                        File marker = new File(dir, "ready-v197.txt");
                        if(READY_WRITTEN.compareAndSet(false,true)){
                            Thread t=new Thread(()->{
                                try(FileOutputStream stream=new FileOutputStream(marker)){
                                    stream.write(("v0.19.7 pid="+android.os.Process.myPid()+"\n").getBytes("UTF-8"));
                                    diagnostic("launcher resumed; ready marker written");
                                }catch(IOException e){READY_WRITTEN.set(false);diagnostic("Ready marker failed");}
                            },"SogouReadyMarker");t.setPriority(Thread.MIN_PRIORITY);t.start();
                        }
                        File queue=new File(dir,"queue-v11");
                        android.content.Context appContext=a.getApplicationContext();
                        AgentProbe.start(appContext);
                        PowerPolicy.install(appContext,()->{
                            if(powerDeferred&&queue.isDirectory())startQueue(p.classLoader,appContext,queue);
                            AutoDispatch.schedule(6000);
                        });
                        if("com.sogou.iot.dolphin.launcher".equals(a.getPackageName())){
                            LiveCaption.attach(a);
                            AutoDispatch.attach(a,()->startAgentWork(p.classLoader,appContext,null));
                        }
                        if(unsafeEngine||RUNNING.get())return;
                        if(StateProbe.startIfRequested(a,dir))return;
                        if(queue.isDirectory()){
                            startQueue(p.classLoader,appContext,queue);return;
                        }
                        File pending = new File(dir, "request.wav");
                        File work = new File(dir, "working.wav");
                        if(new File(dir,"result.json").exists())return;
                        if(!pending.isFile()&&!work.isFile())return;
                        if(!RUNNING.compareAndSet(false,true))return;
                        if(pending.exists()){
                            if(work.exists()||new File(dir,"checkpoint.json").exists()||!pending.renameTo(work)){
                                RUNNING.set(false);diagnostic("request not claimed; ambiguous job state");return;
                            }
                        }
                        android.content.Context app=a.getApplicationContext();
                        Thread t = new Thread(() -> {try{runJob(p.classLoader,app,dir,work,false);}finally{RUNNING.set(false);}}, "SogouASRProbe");
                        t.setPriority(Thread.MIN_PRIORITY);
                        t.start();
                    } catch (Throwable e) {
                        diagnostic("resume hook error: " + e);
                        Log.e(TAG, "Hook error", e);
                    }
                }
            });
            diagnostic("hook installed: " + resume.getDeclaringClass().getName() + ".onResume");
            if("com.sogou.iot.dolphin.launcher".equals(p.packageName)){
                try{LiveCaption.install(p.classLoader);}
                catch(Throwable e){diagnostic("Live caption hook unavailable: "+e.getClass().getSimpleName());}
                try{NativeDetailUi.install(p.classLoader,(activity,entry)->startSelected(p.classLoader,activity,entry));
                    diagnostic("v0.15.1 native detail hook installed");
                }catch(Throwable e){diagnostic("History UI hook unavailable: "+e);}
                try{NativeListStatus.install(p.classLoader);}
                catch(Throwable e){diagnostic("Native list status hook unavailable: "+e);}
                try{NativeRecordingImages.install(p.classLoader);}
                catch(Throwable e){diagnostic("Recording image DAO unavailable: "+e.getClass().getSimpleName());}
                try{NativeDocumentDetail.install(p.classLoader);}
                catch(Throwable e){diagnostic("Native document detail unavailable: "+e.getClass().getSimpleName());}
                try{NativeDocumentList.install(p.classLoader);}
                catch(Throwable e){diagnostic("Native document list unavailable: "+e.getClass().getSimpleName());}
                try{NativeProfileUi.install(p.classLoader);}
                catch(Throwable e){diagnostic("Native profile UI unavailable: "+e);}
                try{NativePairUi.install(p.classLoader);}
                catch(Throwable e){diagnostic("Native pairing page unavailable: "+e);}
                try{BlockDiagnostics.install(p.classLoader);diagnostic("v0.18.3 passive OEM watchdog capture installed");}
                catch(Throwable e){diagnostic("OEM watchdog capture unavailable: "+e);}
            }
        } catch (Throwable e) {
            diagnostic("initialization failed: " + e);
            Log.e(TAG, "Initialization failed", e);
        }
    }

    // Bounded experimental limit: six hours of PCM16 mono at 16 kHz.
    private static final long MAX_SAMPLES = 6L * 3600 * 16000;
    private static final int SEGMENT_SAMPLES = 25 * 16000;
    private static final int MIN_SEGMENT = 20 * 16000;
    private static final int FRAME = 3200;

    // Schema 2: one atomic file per confirmed interval, then an atomic
    // manifest advances the committed prefix. A crash before manifest commit
    // leaves an uncommitted segment which is safely overwritten on retry.
    // Existing schema-1 checkpoints migrate without changing their intervals.
    private static final class Checkpoint {
        final File file, journal;
        final String fingerprint;
        final long samples;
        final JSONArray confirmed=new JSONArray();
        long next;
        int interruptions;
        Checkpoint(File dir,File work)throws Exception{
            file=new File(dir,"checkpoint.json");
            journal=new File(dir,"confirmed-segments-v2");
            try(Wav wav=new Wav(work)){samples=wav.samples;}
            fingerprint=sha256(work);
            android.util.AtomicFile af=new android.util.AtomicFile(file);
            if(!journal.isDirectory()&&!journal.mkdir())throw new IOException("Cannot create checkpoint journal");
            if(file.exists()||new File(file.getPath()+".bak").exists()){
                JSONObject old=new JSONObject(new String(af.readFully(),"UTF-8"));
                int schema=old.getInt("schema");
                if((schema!=1&&schema!=2)||!fingerprint.equals(old.getString("sha256"))||
                    old.getLong("samples")!=samples)throw new IOException("Checkpoint/input mismatch");
                interruptions=old.optInt("interruptions",0);
                JSONArray legacy=schema==1?old.getJSONArray("segments"):null;
                int count=schema==1?legacy.length():old.getInt("segment_count");
                if(count<0||count>samples/MIN_SEGMENT+1)throw new IOException("Invalid checkpoint count");
                for(int i=0;i<count;i++){
                    JSONObject seg=schema==1?legacy.getJSONObject(i):new JSONObject(new String(
                        new android.util.AtomicFile(segmentFile(i)).readFully(),"UTF-8"));
                    long end=seg.getLong("end_sample");
                    if(!seg.getBoolean("confirmed")||!seg.getBoolean("cleanup_ok")||seg.getLong("start_sample")!=next||
                        end<=next||end>samples||end-next>SEGMENT_SAMPLES)throw new IOException("Invalid checkpoint interval");
                    if(schema==1)writeAtomic(segmentFile(i),seg);
                    confirmed.put(seg);next=end;
                }
                if(next!=old.getLong("next_sample"))throw new IOException("Invalid checkpoint offset");
                if(schema==1)save();
            }else{
                // A missing manifest cannot authorize reuse of any stray journal entry.
                save();
            }
        }
        File segmentFile(int index){
            return new File(journal,String.format(java.util.Locale.ROOT,"%06d.json",index));
        }
        void save()throws Exception{
            writeAtomic(file,new JSONObject().put("schema",2).put("sha256",fingerprint)
                .put("samples",samples).put("next_sample",next)
                .put("interruptions",interruptions).put("segment_count",confirmed.length()));
        }
        void append(JSONObject segment)throws Exception{
            long end=segment.getLong("end_sample");
            if(!segment.getBoolean("confirmed")||!segment.getBoolean("cleanup_ok")||segment.getLong("start_sample")!=next||
                end<=next||end>samples||end-next>SEGMENT_SAMPLES)throw new IOException("Noncontiguous checkpoint");
            writeAtomic(segmentFile(confirmed.length()),segment);
            confirmed.put(segment);next=end;
            try{save();}catch(Exception e){confirmed.remove(confirmed.length()-1);next=segment.getLong("start_sample");throw e;}
        }
        String transcript()throws Exception{
            StringBuilder out=new StringBuilder();
            for(int i=0;i<confirmed.length();i++){
                String text=confirmed.getJSONObject(i).getString("text");
                if(!text.isEmpty()){if(out.length()>0)out.append('\n');out.append(text);}
            }
            return out.toString();
        }
    }
    private static String sha256(File file)throws Exception{
        java.security.MessageDigest digest=java.security.MessageDigest.getInstance("SHA-256");
        try(InputStream in=new FileInputStream(file)){
            byte[] buf=new byte[32768];int n;
            while((n=in.read(buf))!=-1)digest.update(buf,0,n);
        }
        StringBuilder hex=new StringBuilder();
        for(byte b:digest.digest())hex.append(String.format(java.util.Locale.ROOT,"%02x",b&255));
        return hex.toString();
    }
    private static void writeAtomic(File file,JSONObject data)throws Exception{
        android.util.AtomicFile atomic=new android.util.AtomicFile(file);
        FileOutputStream out=atomic.startWrite();
        byte[] bytes=data.toString(2).getBytes("UTF-8");
        try{out.write(bytes);out.getFD().sync();atomic.finishWrite(out);}
        catch(Exception e){atomic.failWrite(out);throw e;}
        if(!java.util.Arrays.equals(bytes,atomic.readFully()))throw new IOException("Atomic file verification failed: "+file.getName());
        if(java.util.Arrays.asList("progress.json","result.json","queue-status.json","history-v15-last-submit.json").contains(file.getName()))NativeListStatus.changed();
    }
    private static boolean cancelRequested(File dir){return new File(dir,"cancel.request").exists();}
    private static void progress(File dir,Checkpoint cp,String status)throws Exception{
        writeAtomic(new File(dir,"progress.json"),new JSONObject().put("status",status)
            .put("confirmed_audio_ms",cp.next*1000/16000).put("audio_ms",cp.samples*1000/16000)
            .put("interruptions",cp.interruptions));
    }
    private static boolean runJob(ClassLoader cl,android.content.Context context,File dir,File work,boolean queued){
        long began=SystemClock.elapsedRealtime();
        JSONObject last=new JSONObject();
        JSONArray attempts=new JSONArray();
        Checkpoint cp=null;
        boolean safe=true;
        try{
            cp=new Checkpoint(dir,work);
            if(queued&&!dir.getName().endsWith("-"+cp.fingerprint))throw new IOException("Queue input fingerprint mismatch");
            long initial=cp.next;
            boolean autoResume="com.sogou.iot.dolphin.launcher".equals(context.getPackageName()) && (queued||new File(dir,"test-auto-resume").isFile());
            // Auto-resume is opt-in for the E2 three-layer validation.
            // No engine or wake lock is retained while waiting for recording idle.
            JSONArray waitEvents=new JSONArray();
            int resumesThisRun=0;
            while(true){
                if(cancelRequested(dir)){last=new JSONObject().put("status","cancelled");break;}
                progress(dir,cp,"running");
                safe=false;
                last=runAttempt(cl,context,dir,work,cp);
                safe=last.optBoolean("job_destroy_ok")&&last.optBoolean("attempt_cleanup_ok");
                if(!safe)unsafeEngine=true;
                attempts.put(last);
                String status=last.optString("status");
                if(queued&&safe&&("power_deferred".equals(status)||"power_unavailable".equals(status))){
                    powerDeferred="power_deferred".equals(status);
                    writeAtomic(new File(dir,"progress.json"),new JSONObject().put("status",status)
                        .put("confirmed_audio_ms",cp.next*1000/16000).put("audio_ms",cp.samples*1000/16000)
                        .put("power_signal",last.optString("power_signal")).put("wake_lock_released",last.optBoolean("wake_lock_released")));
                    writeAtomic(new File(dir,"last-power-defer.json"),last);
                    diagnostic("Power deferred: "+last.optString("power_signal"));return false;
                }
                if(!"recording_guard_stop".equals(status)||!last.optBoolean("job_destroy_ok")||
                    !last.optBoolean("attempt_cleanup_ok",false))break;
                cp.interruptions++;cp.save();
                if(!autoResume||++resumesThisRun>=12)break;
                diagnostic("recording preempted ASR; checkpoint_ms="+cp.next*1000/16000+"; engine released");
                progress(dir,cp,"waiting_for_idle");
                RecordingGuard guard=new RecordingGuard((android.media.AudioManager)context.getSystemService(android.content.Context.AUDIO_SERVICE),context.getPackageName());
                guard.discover();
                long waitDeadline=SystemClock.elapsedRealtime()+10*60*1000L;
                long idleSince=-1;
                boolean ready=false;
                String previousSignal="";
                while(SystemClock.elapsedRealtime()<waitDeadline&&!cancelRequested(dir)){
                    try{
                        guard.check();
                        long now=SystemClock.elapsedRealtime();
                        if(idleSince<0)idleSince=now;
                        if(now-idleSince>=6000)ready=true;
                    }catch(RecordingBusy|RecordingUnknown blocked){idleSince=-1;}
                    if(!previousSignal.equals(guard.lastSignal)){
                        previousSignal=guard.lastSignal;
                        JSONObject event=new JSONObject().put("elapsed_ms",SystemClock.elapsedRealtime()-began)
                            .put("signal",previousSignal).put("confirmed_audio_ms",cp.next*1000/16000);
                        waitEvents.put(event);
                        writeAtomic(new File(dir,"progress.json"),new JSONObject().put("status","waiting_for_idle")
                            .put("confirmed_audio_ms",cp.next*1000/16000).put("audio_ms",cp.samples*1000/16000)
                            .put("interruptions",cp.interruptions).put("guard_last_signal",previousSignal));
                        diagnostic("resume wait: "+previousSignal);
                    }
                    if(ready)break;
                    Thread.sleep(2000);
                }
                if(!ready){last=new JSONObject().put("status",cancelRequested(dir)?"cancelled":"resume_wait_timeout");break;}
                diagnostic("capture idle; resuming from checkpoint_ms="+cp.next*1000/16000);
            }
            if(queued&&safe&&("resume_wait_timeout".equals(last.optString("status"))||"recording_guard_unavailable".equals(last.optString("status"))||"recording_guard_stop".equals(last.optString("status")))){
                progress(dir,cp,"deferred");return false;
            }
            JSONObject finalReport=new JSONObject().put("version","0.15.1-poc")
                .put("status",last.optString("status","error")).put("audio_ms",cp.samples*1000/16000)
                .put("confirmed_audio_ms",cp.next*1000/16000).put("segments",cp.confirmed)
                .put("segment_count",cp.confirmed.length()).put("transcript",cp.transcript())
                .put("input_sha256",cp.fingerprint).put("recovered_from_ms",initial*1000/16000)
                .put("interruptions",cp.interruptions).put("auto_resume_test_enabled",autoResume)
                .put("wait_events",waitEvents).put("attempts",attempts).put("last_attempt",last)
                .put("total_ms",SystemClock.elapsedRealtime()-began);
            writeAtomic(new File(dir,"result.json"),finalReport);
            progress(dir,cp,finalReport.getString("status"));
            diagnostic("Job finished: "+finalReport.getString("status")+" confirmed_ms="+cp.next*1000/16000);
            return safe;
        }catch(Throwable e){
            diagnostic("Job error: "+e);
            try{
                JSONObject failure=new JSONObject().put("version","0.15.1-poc").put("status","error")
                    .put("error",e.toString()).put("attempts",attempts);
                if(cp!=null)failure.put("confirmed_audio_ms",cp.next*1000/16000)
                    .put("segments",cp.confirmed).put("transcript",cp.transcript());
                writeAtomic(new File(dir,"result.json"),failure);
            }catch(Throwable ignored){diagnostic("Unable to persist failure: "+ignored);return false;}
            if(!safe)unsafeEngine=true;
            return safe;
        }
    }


    // Queue is opt-in by creating the private queue-v11 directory. Inbox entries
    // are complete directories published by atomic rename, never open recordings.
    private static File[] sortedDirs(File parent,String regex)throws IOException{
        if(!parent.isDirectory()&&!parent.mkdir())throw new IOException("Cannot create "+parent);
        File[] list=parent.listFiles(f->f.isDirectory()&&f.getName().matches(regex));
        if(list==null)throw new IOException("Cannot list "+parent);
        java.util.Arrays.sort(list,java.util.Comparator.comparing(File::getName));
        return list;
    }
    private static void queueStatus(File root,String state,String active,int ok,int failed,int pending,int duplicates)throws Exception{
        writeAtomic(new File(root,"queue-status.json"),new JSONObject().put("status",state)
            .put("active_job",active).put("completed",ok).put("failed",failed)
            .put("pending",pending).put("duplicates",duplicates).put("pid",android.os.Process.myPid()));
    }
    private static void runQueue(ClassLoader cl,android.content.Context context,File root)throws Exception{
        if(!"com.sogou.iot.dolphin.launcher".equals(context.getPackageName()))throw new IOException("Queue E2 only");
        if(new File(root,"history-v14-request").isFile()&&!new File(root,"history-v14-report.json").exists()&&!new File(root,"history-v14-report.json.bak").exists()){
            RecordingGuard importGuard=new RecordingGuard((android.media.AudioManager)context.getSystemService(android.content.Context.AUDIO_SERVICE),context.getPackageName());
            PowerPolicy.Lease importPower=new PowerPolicy.Lease(context);
            try{
                HistoryImport.run(context,root,()->{if(importGuard.paths.isEmpty())importGuard.discover();importGuard.check();importPower.check();});
            }finally{
                if(!importPower.release()){unsafeEngine=true;throw new IOException("Import wake lock release failed");}
                diagnostic("History import lease released; acquisitions="+importPower.acquisitions);
            }
        }
        File inbox=new File(root,"inbox"),jobs=new File(root,"jobs"),dups=new File(root,"duplicates");
        File[] existing=sortedDirs(jobs,"[0-9]{12}-[a-f0-9]{64}");
        sortedDirs(dups,"[0-9]{12}-[a-f0-9]{64}");
        java.util.HashSet<String> seen=new java.util.HashSet<>();
        for(File job:existing)seen.add(job.getName().substring(13));
        for(File entry:sortedDirs(inbox,"[0-9]{12}")){
            File input=new File(entry,"working.wav");
            if(!input.isFile()||input.length()>MAX_SAMPLES*2+1048576)throw new IOException("Invalid inbox input: "+entry.getName());
            // Private directory, only immutable published input allowed.
            if(!entry.getCanonicalFile().equals(new File(inbox.getCanonicalFile(),entry.getName()))||
                !input.getCanonicalFile().equals(new File(entry.getCanonicalFile(),"working.wav")))throw new IOException("Unexpected symbolic link");
            String hash=sha256(input),id=entry.getName()+"-"+hash;
            File target=new File(seen.contains(hash)?dups:jobs,id);
            if(target.exists()||!entry.renameTo(target))throw new IOException("Cannot claim inbox "+entry.getName());
            seen.add(hash);
            diagnostic("Queue claimed "+id+" duplicate="+target.getParentFile().equals(dups));
        }
        File[] batch=sortedDirs(jobs,"[0-9]{12}-[a-f0-9]{64}");
        int duplicateCount=sortedDirs(dups,"[0-9]{12}-[a-f0-9]{64}").length;
        for(File job:batch){
            int ok=0,failed=0,pending=0;
            for(File j:batch){
                File result=new File(j,"result.json");
                if(!result.exists()&&!new File(j,"result.json.bak").exists()){pending++;continue;}
                JSONObject report=new JSONObject(new String(new android.util.AtomicFile(result).readFully(),"UTF-8"));
                if("all_segments_confirmed".equals(report.optString("status")))ok++;else failed++;
            }
            File result=new File(job,"result.json");
            if(result.exists()||new File(job,"result.json.bak").exists())continue;
            queueStatus(root,"running",job.getName(),ok,failed,pending,duplicateCount);
            diagnostic("Queue start "+job.getName());
            File work=new File(job,"working.wav");
            if(!work.isFile()){
                writeAtomic(result,new JSONObject().put("version","0.15.1-poc").put("status","error").put("error","Queue input fingerprint mismatch"));
                continue;
            }
            if(!runJob(cl,context,job,work,true)){
                queueStatus(root,unsafeEngine?"unsafe_engine":"deferred",job.getName(),ok,failed,pending,duplicateCount);
                diagnostic("Queue halted safely at "+job.getName());return;
            }
        }
        int ok=0,failed=0;
        for(File j:batch){
            JSONObject report=new JSONObject(new String(new android.util.AtomicFile(new File(j,"result.json")).readFully(),"UTF-8"));
            if("all_segments_confirmed".equals(report.optString("status")))ok++;else failed++;
        }
        queueStatus(root,"drained","",ok,failed,0,duplicateCount);
        diagnostic("Queue drained completed="+ok+" failed="+failed+" duplicates="+duplicateCount);
    }

    private static JSONObject runAttempt(ClassLoader cl, android.content.Context context, File dir, File work,Checkpoint cp) {
        JSONObject report = new JSONObject();
        JSONArray segments = new JSONArray();
        long began = SystemClock.elapsedRealtime();
        long baseline = rssKiB(), peak = baseline;
        StringBuilder transcript = new StringBuilder();
        boolean complete = true;
        boolean cleanupOk=true;
        int processed = 0;
        Object sharedEngine = null;
        Method destroyShared = null;
        boolean destroyed = false;
        boolean reuse = !new File(dir,"new-engine-per-segment").isFile();
        android.media.AudioManager audio = (android.media.AudioManager)context.getSystemService(android.content.Context.AUDIO_SERVICE);
        RecordingGuard guard = new RecordingGuard(audio, context.getPackageName());
        long confirmedAudioMs=cp.next*1000/16000;
        PowerPolicy.Lease power=new PowerPolicy.Lease(context);
        try (Wav wav = new Wav(work)) {
            wav.seekSample(cp.next);
            report.put("version","0.15.1-poc").put("audio_ms",wav.samples*1000L/16000)
                  .put("segments",segments).put("attempt_start_ms",cp.next*1000/16000).put("rss_before_kib",baseline)
                  .put("engine_mode",reuse?"reuse_per_job":"new_per_segment")
                  .put("memory_before",memory()).put("recording_guard","oem_android_and_alsa_capture_poll");
            if(wav.remaining==0){report.put("status","all_segments_confirmed").put("processed_audio_ms",wav.samples*1000/16000);return report;}
            guard.discover();
            report.put("alsa_capture_paths",new JSONArray(guard.paths));
            guard.check();power.check();
            if (!new File(MODEL).isFile()) throw new IOException("Chinese model missing");
            Class<?> c = Class.forName(BF,true,cl);
            Class<?> cb = Class.forName(CALLBACK,false,cl);
            Method init=c.getMethod("init",String.class), start=c.getMethod("start",String.class,cb),
                feed=c.getMethod("processSoundData",short[].class,int.class),
                stop=c.getMethod("stop"), destroy=c.getMethod("destroy");
            destroyShared=destroy;
            while (wav.remaining > 0) {
                if(new File(dir,"cancel.request").exists()){
                    complete=false; report.put("cancelled",true); break;
                }
                guard.check();power.check();
                long from = wav.samples-wav.remaining;
                // Scan at most one bounded window, then rewind. Prefer a quiet cut,
                // but never discard samples or introduce an overlapping input interval.
                int count=wav.chooseSegment();
                JSONObject segment=new JSONObject().put("start_ms",from*1000L/16000)
                    .put("end_ms",(from+count)*1000L/16000).put("start_sample",from).put("end_sample",from+count);
                segments.put(segment);
                diagnostic("segment "+segments.length()+" started; audio_ms="+count*1000L/16000);
                long segBegan=SystemClock.elapsedRealtime();
                Object engine=reuse?sharedEngine:null;
                boolean started=false, clean=true;
                segment.put("memory_before",memory());
                Result result=new Result();
                long localPeak=rssKiB(), initMs=0, feedMs=0, stopMs=0, drainMs=0;
                try {
                    Object listener=Proxy.newProxyInstance(cl,new Class<?>[]{cb},(proxy,method,args)->{
                        String name=method.getName();
                        if("hashCode".equals(name)) return System.identityHashCode(proxy);
                        if("equals".equals(name)) return proxy==args[0];
                        if("toString".equals(name)) return "SogouASRProbeCallback";
                        if("onAsrResult".equals(name)&&args!=null&&args.length==1)
                            result.accept(String.valueOf(args[0]));
                        return null;
                    });
                    long mark=SystemClock.elapsedRealtime();
                    guard.check();power.check();
                    int rc;
                    if(engine==null){
                        engine=c.getDeclaredConstructor().newInstance();
                        if(reuse)sharedEngine=engine;
                        rc=(Integer)init.invoke(engine,new JSONObject().put("service","local")
                             .put("lang","zh").put("local_butterfly_model_file_path",MODEL).toString());
                        initMs=SystemClock.elapsedRealtime()-mark;
                        segment.put("init_rc",rc).put("engine_reused",false);
                        if(rc!=0)throw new IOException("init rc="+rc);
                    } else {
                        segment.put("engine_reused",true);
                    }
                    segment.put("memory_after_init",memory());
                    guard.check();power.check();
                    rc=(Integer)start.invoke(engine,"{}",listener);
                    segment.put("start_rc",rc);
                    if(rc!=0)throw new IOException("start rc="+rc);
                    started=true;
                    mark=SystemClock.elapsedRealtime();
                    long nextSample=mark;
                    int remaining=count,seq=0;
                    while(remaining>0){
                        guard.check();power.check();
                        if(new File(dir,"cancel.request").exists()){
                            report.put("cancelled",true);
                            throw new IOException("operator cancelled");
                        }
                        short[] block=wav.read(Math.min(FRAME,remaining));
                        remaining-=block.length;
                        rc=(Integer)feed.invoke(engine,block,++seq);
                        if(rc!=0)throw new IOException("feed rc="+rc+" block="+seq);
                        long now=SystemClock.elapsedRealtime();
                        if(now>=nextSample){localPeak=Math.max(localPeak,rssKiB());nextSample=now+1000;}
                    }
                    feedMs=SystemClock.elapsedRealtime()-mark;
                    localPeak=Math.max(localPeak,rssKiB());
                    guard.check();power.check();
                    rc=(Integer)feed.invoke(engine,new short[16000],++seq);
                    segment.put("tail_rc",rc);
                    if(rc!=0)throw new IOException("tail rc="+rc);
                    guard.check();power.check();
                    result.inputEnded=true;
                    rc=(Integer)feed.invoke(engine,new short[1600],-1);
                    segment.put("end_rc",rc);
                    if(rc!=0)throw new IOException("end rc="+rc);
                    // v0.3 established that stop() delivers the final callback.
                    // Short drain is experimental; do not manufacture success if no final arrives.
                    mark=SystemClock.elapsedRealtime();
                    long drainDeadline=mark+250;
                    while(SystemClock.elapsedRealtime()<drainDeadline){guard.check();power.check();Thread.sleep(25);}
                    guard.check();power.check();
                    drainMs=SystemClock.elapsedRealtime()-mark;
                    mark=SystemClock.elapsedRealtime();
                    started=false; // never retry a failed native stop on the same instance
                    try {stop.invoke(engine);} catch(Throwable e){clean=false;throw e;}
                    stopMs=SystemClock.elapsedRealtime()-mark;
                    long deadline=SystemClock.elapsedRealtime()+1500;
                    while(SystemClock.elapsedRealtime()<deadline){
                        guard.check();power.check();
                        if(result.finalAfterInput && SystemClock.elapsedRealtime()-result.lastCallback>=250)break;
                        Thread.sleep(25);
                    }
                    guard.check();power.check();
                    if(cancelRequested(dir)){report.put("cancelled",true);throw new IOException("operator cancelled");}
                    localPeak=Math.max(localPeak,rssKiB());
                } catch(Throwable e) {
                    if(e instanceof PowerPolicy.Blocked) report.put("power_deferred",true);
                    if(e instanceof PowerPolicy.Unavailable) report.put("power_unavailable",true);
                    if(e instanceof RecordingBusy) report.put("recording_guard_triggered",true);
                    if(e instanceof RecordingUnknown) report.put("recording_guard_unavailable",true);
                    segment.put("error",e.toString());
                    complete=false;
                } finally {
                    if(started && engine!=null)try{stop.invoke(engine);}catch(Throwable e){clean=false;}
                    segment.put("memory_after_stop",memory());
                    if(!reuse && engine!=null)try{destroy.invoke(engine);}catch(Throwable e){clean=false;}
                    segment.put("memory_after_segment_cleanup",memory());
                }
                synchronized(result){
                    String finalText=result.finalText.toString();
                    boolean confirmed=clean && !segment.has("error") && !result.error
                        && result.finalAfterInput;
                    segment.put("confirmed",confirmed).put("cleanup_ok",clean)
                        .put("callback_count",result.callbacks).put("break_count",result.breaks)
                        .put("text",finalText).put("partial_candidate",result.partial)
                        .put("init_ms",initMs).put("feed_ms",feedMs).put("drain_ms",drainMs)
                        .put("stop_ms",stopMs).put("total_ms",SystemClock.elapsedRealtime()-segBegan)
                        .put("rss_sampled_peak_kib",localPeak);
                    if(!clean)cleanupOk=false;
                    if(!confirmed)complete=false;
                    if(confirmed){cp.append(segment);confirmedAudioMs=cp.next*1000/16000;progress(dir,cp,"running");}
                    if(confirmed && !finalText.isEmpty()){
                        if(transcript.length()>0)transcript.append('\n');
                        transcript.append(finalText);
                    }
                }
                peak=Math.max(peak,localPeak);
                processed++;
                // Fail closed on engine errors; later intervals have not been processed.
                if(!complete)break;
            }
            report.put("status",report.optBoolean("recording_guard_triggered",false) ? "recording_guard_stop" : report.optBoolean("recording_guard_unavailable",false) ? "recording_guard_unavailable" : report.optBoolean("power_deferred",false) ? "power_deferred" : report.optBoolean("power_unavailable",false) ? "power_unavailable" : report.optBoolean("cancelled",false) ? "cancelled" : complete && wav.remaining==0 ? "all_segments_confirmed":"incomplete")
                  .put("processed_audio_ms",(wav.samples-wav.remaining)*1000L/16000);
        } catch(Throwable e){
            try{report.put("status",e instanceof RecordingBusy?"recording_guard_stop":e instanceof RecordingUnknown?"recording_guard_unavailable":e instanceof PowerPolicy.Blocked?"power_deferred":e instanceof PowerPolicy.Unavailable?"power_unavailable":"error").put("error",e.toString());
                if(e instanceof RecordingBusy)report.put("recording_guard_triggered",true);
                if(e instanceof RecordingUnknown)report.put("recording_guard_unavailable",true);}catch(Exception ignored){}
        } finally {
            try{
                report.put("memory_before_job_destroy",memory());
                if(sharedEngine!=null){
                    try{destroyShared.invoke(sharedEngine);destroyed=true;}
                    catch(Throwable e){report.put("status","error").put("destroy_error",e.toString());}
                }
                report.put("attempt_cleanup_ok",cleanupOk).put("job_destroy_ok",(!reuse||sharedEngine==null||destroyed)&&cleanupOk)
                    .put("memory_after_job_destroy",memory());
                report.put("segment_count",processed).put("transcript",transcript.toString())
                    .put("confirmed_audio_ms",confirmedAudioMs).put("guard_checks",guard.checks)
                    .put("guard_last_signal",guard.lastSignal).put("alsa_capture_paths",new JSONArray(guard.paths))
                    .put("rss_sampled_peak_kib",peak).put("rss_after_kib",rssKiB())
                    .put("total_ms",SystemClock.elapsedRealtime()-began);
                diagnostic("Attempt finished: "+report.optString("status")+", ms="+report.optLong("total_ms"));
            }catch(Exception e){diagnostic("attempt report failed: "+e);}
            finally{
                boolean released=power.release();
                try{report.put("wake_lock_released",released).put("wake_lock_acquisitions",power.acquisitions)
                    .put("power_signal",power.lastSignal).put("power_samples",power.samples);
                    if(!released)report.put("attempt_cleanup_ok",false).put("job_destroy_ok",false).put("status","error");
                }catch(Exception ignored){}
                diagnostic("Power lease released="+released+" acquisitions="+power.acquisitions+" signal="+power.lastSignal);
            }
        }
        return report;
    }

    private static final class Result {
        volatile boolean inputEnded, finalAfterInput, error;
        volatile long lastCallback;
        int callbacks, breaks;
        String partial="";
        final StringBuilder finalText=new StringBuilder();
        String lastFinal="";
        synchronized void accept(String raw) {
            lastCallback=SystemClock.elapsedRealtime();
            callbacks++;
            try{
                JSONObject json=new JSONObject(raw);
                if(json.optInt("status",-1)!=0){error=true;return;}
                JSONArray rows=json.optJSONArray("result");
                if(rows==null)return;
                for(int i=0;i<rows.length();i++){
                    JSONObject row=rows.optJSONObject(i);
                    if(row==null)continue;
                    if(!"local".equals(row.optString("service"))){error=true;continue;}
                    String text=row.optString("text","");
                    boolean end=row.optBoolean("isbreak",false) || "1".equals(row.optString("isbreak"));
                    partial=text;
                    if(end){
                        breaks++;
                        if(inputEnded)finalAfterInput=true;
                        // Identical repeated final callbacks are not appended twice.
                        // More complex OEM cumulative-vs-segment semantics remain to be validated.
                        if(!text.isEmpty()&&!text.equals(lastFinal)){
                            if(finalText.length()>0)finalText.append('\n');
                            finalText.append(text);lastFinal=text;
                        }
                    }
                }
            }catch(Exception e){error=true;}
        }
    }

    private static final class RecordingBusy extends IOException {
        RecordingBusy(String message){super(message);}
    }

    private static final class RecordingUnknown extends IOException {
        RecordingUnknown(String message){super(message);}
        RecordingUnknown(String message,Throwable cause){super(message,cause);}
    }

    // Job-local discovery, read-only ALSA status files. No microphone opens,
    // subprocesses, or idle monitoring. Treat any non-closed capture as busy.
    private static final class RecordingGuard {
        final android.media.AudioManager audio;
        final String pkg;
        final OemRecordingState oem=new OemRecordingState();
        final java.util.ArrayList<String> paths=new java.util.ArrayList<>();
        long checks;
        String lastSignal="not_checked";
        RecordingGuard(android.media.AudioManager audio,String pkg){this.audio=audio;this.pkg=pkg;}
        void discover() throws IOException {
            File[] cards=new File("/proc/asound").listFiles();
            if(cards==null)throw unknown("ALSA card enumeration unavailable",null);
            for(File card:cards){
                if(!card.getName().matches("card[0-9]+"))continue;
                File[] pcms=card.listFiles();
                if(pcms==null)throw unknown("ALSA PCM enumeration unavailable: "+card,null);
                for(File pcm:pcms){
                    if(!pcm.getName().matches("pcm[0-9]+c"))continue;
                    File[] subs=pcm.listFiles();
                    if(subs==null)throw unknown("ALSA substream enumeration unavailable: "+pcm,null);
                    int found=0;
                    for(File sub:subs){
                        if(!sub.getName().matches("sub[0-9]+"))continue;
                        paths.add(new File(sub,"status").getAbsolutePath());
                        found++;
                    }
                    if(found==0)throw unknown("No capture substream: "+pcm,null);
                }
            }
            java.util.Collections.sort(paths);
            if(paths.isEmpty())throw unknown("No ALSA capture status files",null);
            // E2 verified in hardware report. S1 enumeration remains experimental.
            if("com.sogou.iot.dolphin.launcher".equals(pkg) &&
               !paths.contains("/proc/asound/card1/pcm1c/sub0/status"))
                throw unknown("Verified E2 capture path missing",null);
        }
        private RecordingUnknown unknown(String message,Throwable cause){
            lastSignal="unknown: "+message;
            return new RecordingUnknown(message,cause);
        }
        void check() throws IOException {
            checks++;
            OemRecordingState.Snapshot snapshot;
            try{snapshot=oem.read();}catch(IOException e){throw unknown("OEM session state unavailable: "+e.getMessage(),e);}
            if(!snapshot.idle()){
                lastSignal=snapshot.signal();
                throw new RecordingBusy("OEM recording session not idle: "+lastSignal);
            }
            if(audio==null)throw unknown("Android recording service unavailable",null);
            try{
                java.util.List<android.media.AudioRecordingConfiguration> active=audio.getActiveRecordingConfigurations();
                if(active==null)throw unknown("Android recording state unavailable",null);
                if(!active.isEmpty()){
                    lastSignal="android_active";
                    throw new RecordingBusy("Active Android audio recording; yield ASR");
                }
            }catch(SecurityException e){throw unknown("Android recording state access denied",e);}
            if(paths.isEmpty())throw unknown("ALSA capture paths not discovered",null);
            for(String path:paths){
                String first;
                try(BufferedReader reader=new BufferedReader(new FileReader(path))){
                    first=reader.readLine();
                }catch(IOException|SecurityException e){throw unknown("Cannot read "+path,e);}
                if(first==null)throw unknown("Empty status: "+path,null);
                String state=first.trim();
                if("closed".equals(state))continue;
                if(state.startsWith("state:")){
                    String value=state.substring(6).trim();
                    if(value.isEmpty())throw unknown("Missing PCM state: "+path,null);
                    lastSignal=path+" "+value;
                    throw new RecordingBusy("ALSA capture is not closed: "+lastSignal);
                }
                throw unknown("Unrecognized PCM status: "+path+" "+state,null);
            }
            lastSignal="all_three_layers_idle";
        }
    }

    private static JSONObject memory() {
        JSONObject out=new JSONObject();
        try {
            out.put("rss_kib",rssKiB())
                .put("native_alloc_kib",android.os.Debug.getNativeHeapAllocatedSize()/1024)
                .put("native_size_kib",android.os.Debug.getNativeHeapSize()/1024);
            try(BufferedReader r=new BufferedReader(new FileReader("/proc/self/status"))){
                String line;
                while((line=r.readLine())!=null){
                    if(line.startsWith("RssAnon:")||line.startsWith("RssFile:")||
                        line.startsWith("VmSwap:")||line.startsWith("VmHWM:")){
                        String[] parts=line.trim().split("\\s+");
                        out.put(parts[0].replace(":","")+"_kib",Long.parseLong(parts[1]));
                    }
                }
            }
        }catch(Exception ignored){}
        return out;
    }

    private static long rssKiB(){
        try(BufferedReader r=new BufferedReader(new FileReader("/proc/self/status"))){
            String line;
            while((line=r.readLine())!=null)
                if(line.startsWith("VmRSS:"))return Long.parseLong(line.trim().split("\\s+")[1]);
        }catch(Exception ignored){}
        return -1;
    }

    /** RIFF chunk parser: reject unknown formats instead of guessing or touching original recordings. */
    static final class Wav implements Closeable {
        final RandomAccessFile f;
        final long samples;
        final long dataOffset;
        long remaining;
        Wav(File path) throws IOException {
            f = new RandomAccessFile(path,"r");
            try {
                if (f.length() < 44 || f.length() > MAX_SAMPLES*2+1048576) throw new IOException("Invalid input size");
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
                if(!format || offset<0 || bytes<2 || (bytes&1)!=0 || bytes>MAX_SAMPLES*2)
                    throw new IOException("Requires nonempty audio <=6 hours");
                f.seek(offset); dataOffset=offset; samples=bytes/2; remaining=samples;
            } catch (IOException|RuntimeException e) { f.close(); throw e; }
        }
        void seekSample(long sample)throws IOException{
            if(sample<0||sample>samples)throw new IOException("Invalid resume offset");
            f.seek(dataOffset+sample*2);remaining=samples-sample;
        }
        int chooseSegment() throws IOException {
            if(remaining<=SEGMENT_SAMPLES)return (int)remaining;
            long position=f.getFilePointer();
            long original=remaining;
            int best=SEGMENT_SAMPLES;
            double bestEnergy=Double.POSITIVE_INFINITY;
            try{
                f.seek(position+MIN_SEGMENT*2L);
                remaining=original-MIN_SEGMENT;
                for(int at=MIN_SEGMENT;at<SEGMENT_SAMPLES;at+=FRAME){
                    short[] frame=read(Math.min(FRAME,SEGMENT_SAMPLES-at));
                    double energy=0;
                    for(short x:frame)energy+=(double)x*x;
                    energy/=frame.length;
                    if(energy<bestEnergy){bestEnergy=energy;best=at+frame.length/2;}
                }
                return best;
            }finally{f.seek(position);remaining=original;}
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
