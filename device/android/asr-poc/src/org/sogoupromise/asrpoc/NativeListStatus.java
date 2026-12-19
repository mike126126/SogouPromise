package org.sogoupromise.asrpoc;

import android.content.Context;
import android.os.*;
import android.view.*;
import android.widget.TextView;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.ref.WeakReference;
import java.lang.reflect.*;
import java.util.*;

/** E2: read-only overlay on the original list content preview. No new views or OEM DB writes. */
final class NativeListStatus {
    private static final String FRAGMENT="com.sogou.iot.b1pro.launcher.ui.record.RecordListFragment";
    private static final int CONTENT=0x7f0a026f,UNTRANS=0x7f1204fc;
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final WeakHashMap<View,Row> rows=new WeakHashMap<>();
    private static final ThreadLocal<Binding> binding=new ThreadLocal<>();
    private static WeakReference<View> listRoot=new WeakReference<>(null);
    private static boolean visible,reading,dirty,cloudReading;
    private static int cloudCursor;
    private static long cloudLast;
    private static Method getView,getContentTextView,getTitleTextView,getStorageIcon,getBtnDelete,sessionId,recognizePath,inTrash,sessionType;
    private static final Map<String,Cached> finished=new LinkedHashMap<String,Cached>(32,0.75f,true){
        @Override protected boolean removeEldestEntry(Map.Entry<String,Cached> e){return size()>128;}
    };
    private static final class Cached{
        final long size,mtime;final Preview preview;
        Cached(File f,Preview preview){size=f.length();mtime=f.lastModified();this.preview=preview;}
    }
    private static final class Preview{
        final String text;final boolean complete;
        Preview(String t,boolean c){text=t;complete=c;}
    }
    private static Preview status(String text){return new Preview(text,false);}
    private static Preview transcript(String text){
        // Use the actual transcript, not an invented summary or status. Keep the
        // original TextView's three-line ellipsize behavior.
        String flat=text.replaceAll("[\\s\\u3000]+"," ").trim();
        if(flat.isEmpty())return new Preview("（未识别到文字）",true);
        int count=flat.codePointCount(0,flat.length());
        if(count>240)flat=flat.substring(0,flat.offsetByCodePoints(0,240))+"…";
        return new Preview(flat,true);
    }
    private static final class Binding{
        final Object adapter,holder;Object session;boolean conflict;
        View.OnClickListener deleteListener;
        Binding(Object a,Object h){adapter=a;holder=h;}
        void accept(Object s){if(session!=null&&session!=s)conflict=true;else session=s;}
    }
    private static final class Row{
        final WeakReference<View> view;
        final WeakReference<TextView> label,title;
        final WeakReference<android.widget.ImageView> storageIcon;
        final android.graphics.drawable.Drawable originalIcon;
        final int originalIconVisibility;
        android.graphics.drawable.Drawable appliedIcon;
        final String id,path;
        CharSequence original,originalTitle;
        final int originalLines,originalMaxHeight;
        final android.text.TextUtils.TruncateAt originalEllipsize;
        final boolean localPreview;
        String applied,appliedTitle;
        boolean cloudOverview;
        Row(View v,TextView l,TextView t,android.widget.ImageView icon,String i,String p,boolean local){
            storageIcon=new WeakReference<>(icon);originalIcon=icon==null?null:icon.getDrawable();originalIconVisibility=icon==null?View.GONE:icon.getVisibility();
            view=new WeakReference<>(v);label=new WeakReference<>(l);title=new WeakReference<>(t);
            id=i;path=p;original=l.getText();originalTitle=t.getText();localPreview=local;
            originalLines=l.getMaxLines();originalMaxHeight=l.getMaxHeight();originalEllipsize=l.getEllipsize();
            l.setMaxLines(2);l.setEllipsize(android.text.TextUtils.TruncateAt.END);
        }
        void restoreContent(){
            TextView t=label.get();
            if(t!=null&&applied!=null&&applied.contentEquals(t.getText()))t.setText(original);
            applied=null;cloudOverview=false;
        }
        void restoreTitle(){
            TextView t=title.get();
            if(t!=null&&appliedTitle!=null&&appliedTitle.contentEquals(t.getText()))t.setText(originalTitle);
            appliedTitle=null;
        }
        void restore(){
            restoreContent();restoreTitle();
            android.widget.ImageView icon=storageIcon.get();if(icon!=null&&appliedIcon!=null&&icon.getDrawable()==appliedIcon){icon.setImageDrawable(originalIcon);icon.setVisibility(originalIconVisibility);}appliedIcon=null;
            TextView t=label.get();
            if(t!=null){if(originalLines>=0)t.setMaxLines(originalLines);else if(originalMaxHeight>=0)t.setMaxHeight(originalMaxHeight);t.setEllipsize(originalEllipsize);}
        }
    }
    private static final Runnable CLOUD_REFRESH=()->refreshCloud();
    private static final Runnable REFRESH=()->refresh();
    private static void log(String s){
        try{XposedBridge.class.getMethod("log",String.class).invoke(null,"SogouASRProbe "+s);}
        catch(Exception ignored){}
    }
    static void install(ClassLoader cl)throws Exception{
        Class<?> f=Class.forName(FRAGMENT,false,cl);
        Class<?> a=Class.forName(FRAGMENT+"$RecordListAdapters",false,cl);
        Class<?> h=Class.forName(FRAGMENT+"$RecordListViewHolder",false,cl);
        Class<?> vh=Class.forName("androidx.recyclerview.widget.RecyclerView$ViewHolder",false,cl);
        Class<?> s=Class.forName("com.sogou.iot.b1pro.launcher.db.Session",false,cl);
        Class<?> c4=Class.forName(a.getName()+"$onBindViewHolder$4",false,cl);
        Class<?> c5=Class.forName(a.getName()+"$onBindViewHolder$5",false,cl);
        Class<?> c6=Class.forName(a.getName()+"$onBindViewHolder$6",false,cl);
        getView=h.getMethod("getView");getContentTextView=h.getMethod("getContentTextView");getTitleTextView=h.getMethod("getTitleTextView");getStorageIcon=h.getMethod("getIv_list_item_upordown");getBtnDelete=h.getMethod("getBtnDelete");
        sessionId=s.getMethod("getSessionId");recognizePath=s.getMethod("getRecognizePath");
        inTrash=s.getMethod("getInTrash");sessionType=s.getMethod("getSessionType");
        Constructor<?> k4=c4.getDeclaredConstructor(a,s);
        Constructor<?> k5=c5.getDeclaredConstructor(a,s,int.class);
        Constructor<?> k6=c6.getDeclaredConstructor(a,int.class,s,vh);
        Method bind=a.getDeclaredMethod("onBindViewHolder",vh,int.class);
        Method created=f.getDeclaredMethod("onViewCreated",View.class,Bundle.class);
        Method resume=f.getDeclaredMethod("onResume"),pause=f.getDeclaredMethod("onPause"),destroy=f.getDeclaredMethod("onDestroyView");
        XposedBridge.hookMethod(View.class.getMethod("setOnClickListener",View.OnClickListener.class),new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b==null)return;
                try{if(getBtnDelete.invoke(b.holder)==p.thisObject&&p.args[0] instanceof View.OnClickListener)b.deleteListener=(View.OnClickListener)p.args[0];}catch(Exception ignored){}
            }
        });
        // The actual Session passed to the OEM row's click listeners is authoritative.
        // No memo-offset arithmetic or title-based matching.
        XposedBridge.hookMethod(k4,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b!=null&&b.adapter==p.args[0])b.accept(p.args[1]);
            }
        });
        XposedBridge.hookMethod(k5,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b!=null&&b.adapter==p.args[0])b.accept(p.args[1]);
            }
        });
        XposedBridge.hookMethod(k6,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();if(b!=null&&b.adapter==p.args[0]&&b.holder==p.args[3])b.accept(p.args[2]);
            }
        });
        XposedBridge.hookMethod(bind,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                binding.remove();
                try{
                    if(!h.isInstance(p.args[0])||Looper.myLooper()!=Looper.getMainLooper())return;
                    View v=(View)getView.invoke(p.args[0]);Row old=rows.remove(v);if(old!=null)old.restore();
                    binding.set(new Binding(p.thisObject,p.args[0]));
                }catch(Throwable ignored){}
            }
            @Override protected void afterHookedMethod(MethodHookParam p){
                Binding b=binding.get();binding.remove();
                if(b==null||b.adapter!=p.thisObject||b.holder!=p.args[0]||b.session==null||b.conflict)return;
                try{
                    Object session=b.session;
                    if(!"Shorthand".equals(String.valueOf(sessionType.invoke(session)))||((Number)inTrash.invoke(session)).intValue()!=0)return;
                    long id=((Number)sessionId.invoke(session)).longValue();Object raw=recognizePath.invoke(session);
                    if(id<=0||!(raw instanceof String)||!((String)raw).startsWith("/"))return;
                    View v=(View)getView.invoke(b.holder);
                    TextView target=(TextView)getContentTextView.invoke(b.holder);
                    if(target==null||target.getId()!=CONTENT||v.findViewById(CONTENT)!=target)return;
                    TextView title=(TextView)getTitleTextView.invoke(b.holder);
                    if(title==null||title==target||!belongs(title,v))return;
                    boolean local=isUntrans(target,v.getResources().getString(UNTRANS));
                    android.widget.ImageView icon=(android.widget.ImageView)getStorageIcon.invoke(b.holder);
                    if(icon!=null&&!belongs(icon,v))icon=null;
                    Row row=new Row(v,target,title,icon,Long.toString(id),(String)raw,local);rows.put(v,row);
                    View delete=(View)getBtnDelete.invoke(b.holder);View.OnClickListener original=b.deleteListener;
                    if(delete!=null&&original!=null&&belongs(delete,v))delete.setOnClickListener(w->{
                        android.app.Activity a=NativeRecordDeletion.activity(v.getContext());
                        if(a==null||rows.get(v)!=row){return;}
                        NativeRecordDeletion.show(a,new NativeRecordDeletion.Target(){
                            @Override public HistoryImport.Entry resolve()throws Exception{for(HistoryImport.Entry e:HistoryImport.catalog(a.getApplicationContext()))if(e.id.equals(row.id)&&e.path.equals(new File(row.path).getCanonicalPath()))return e;return null;}
                            @Override public boolean live(){return rows.get(v)==row&&v.isAttachedToWindow()&&v.isShown();}
                            @Override public void nativeConfirmation(){original.onClick(delete);}
                        });
                    });
                    if(!v.isAttachedToWindow())v.addOnAttachStateChangeListener(new View.OnAttachStateChangeListener(){
                        @Override public void onViewAttachedToWindow(View view){
                            view.removeOnAttachStateChangeListener(this);
                            if(rows.get(view)==row)changed();
                        }
                        @Override public void onViewDetachedFromWindow(View view){}
                    });
                    changed();
                }catch(Throwable e){log("v0.17.2 list row refused: "+e.getClass().getSimpleName());}
            }
        });
        XposedBridge.hookMethod(created,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                View v=(View)p.args[0];listRoot=new WeakReference<>(v);visible=true;
                v.getViewTreeObserver().addOnWindowFocusChangeListener(hasFocus->{if(hasFocus&&listRoot.get()==v)changed();});
                changed();
            }
        });
        XposedBridge.hookMethod(resume,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){visible=true;changed();}
        });
        XposedBridge.hookMethod(pause,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){visible=false;MAIN.removeCallbacks(REFRESH);MAIN.removeCallbacks(CLOUD_REFRESH);}
        });
        XposedBridge.hookMethod(destroy,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                visible=false;listRoot.clear();for(Row row:rows.values())row.restore();rows.clear();MAIN.removeCallbacks(REFRESH);MAIN.removeCallbacks(CLOUD_REFRESH);cloudLast=0;
            }
        });
        log("v0.17.2 native list hook installed");
    }
    private static boolean isUntrans(TextView v,String original){
        if(v==null)return false;
        String text=v.getText().toString().trim();
        return original.equals(text)||"未转写".equals(text)||"(未转写)".equals(text)||"（未转写）".equals(text);
    }
    static void changed(){
        if(Looper.myLooper()!=Looper.getMainLooper()){MAIN.post(()->changed());return;}
        dirty=true;
        scheduleCloud();
        if(visible&&!reading){
            MAIN.removeCallbacks(REFRESH);MAIN.postDelayed(REFRESH,300);
        }
    }
    private static boolean belongs(View v,View root){
        if(v==null||root==null)return false;
        for(View x=v;x!=null;){if(x==root)return true;ViewParent p=x.getParent();x=p instanceof View?(View)p:null;}
        return false;
    }
    private static boolean active(View root){
        if(!visible||root==null||!root.isAttachedToWindow()||!root.isShown()||root.getWindowVisibility()!=View.VISIBLE)return false;
        PowerManager pm=(PowerManager)root.getContext().getSystemService(Context.POWER_SERVICE);
        return pm!=null&&pm.isInteractive();
    }
    private static void refresh(){
        View root=listRoot.get();
        if(reading||!active(root)||!dirty)return;
        dirty=false;
        ArrayList<Row> batch=new ArrayList<>();
        for(Row row:rows.values()){
            View v=row.view.get();TextView label=row.label.get();
            if(row.localPreview&&v!=null&&label!=null&&v.isShown()&&v.isAttachedToWindow()&&belongs(v,root))batch.add(row);
        }
        if(batch.isEmpty())return;
        reading=true;Context app=root.getContext().getApplicationContext();
        Thread worker=new Thread(()->{
            Map<Row,Preview> updates=new IdentityHashMap<>();
            try{
                Map<String,HistoryImport.Entry> entries=new HashMap<>();
                for(HistoryImport.Entry e:HistoryImport.catalog(app))entries.put(e.id,e);
                JSONObject agent=null;try{agent=AgentProbe.request(new JSONObject().put("op","status"));}catch(Exception ignored){}
                File q=new File(app.getFilesDir(),"sogoupromise-asr-poc/queue-v11");
                for(Row row:batch){
                    try{
                        HistoryImport.Entry e=entries.get(row.id);
                        if(e==null||!new File(row.path).getCanonicalPath().equals(e.path))continue;
                        Preview label=resolve(q,e,agent);
                        if(label!=null)updates.put(row,label);
                    }catch(Exception ignored){}
                }
            }catch(Exception e){log("v0.17.2 list refresh deferred: "+e.getClass().getSimpleName());}
            MAIN.post(()->{
                try{
                    View current=listRoot.get();
                    if(current!=root||!active(current))return;
                    for(Row row:batch){
                        View v=row.view.get();TextView t=row.label.get();
                        if(v==null||t==null||rows.get(v)!=row||!belongs(v,current)||!v.isShown())continue;
                        if(row.cloudOverview)continue;
                        Preview value=updates.get(row);
                        if(value==null){row.restoreContent();continue;}
                        if(row.applied==null){
                            if(!isUntrans(t,t.getResources().getString(UNTRANS)))continue;
                            row.original=t.getText();
                        }else if(!row.applied.contentEquals(t.getText())){
                            row.applied=null;if(!isUntrans(t,t.getResources().getString(UNTRANS)))continue;
                            row.original=t.getText();
                        }
                        String label=value.complete?value.text:
                            row.original.toString().startsWith("(")?"("+value.text+")":
                            row.original.toString().startsWith("（")?"（"+value.text+"）":value.text;
                        if(!label.contentEquals(t.getText()))t.setText(label);
                        row.applied=label;
                        if(value.complete&&t.isShown()&&label.contentEquals(t.getText()))marker(app,row.id,t.getId(),label);
                    }
                }finally{reading=false;if(dirty)changed();}
            });
        },"SogouListStatus");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
    private static void scheduleCloud(){
        if(!visible||cloudReading)return;
        MAIN.removeCallbacks(CLOUD_REFRESH);
        long delay=Math.max(500,15000-(SystemClock.elapsedRealtime()-cloudLast));
        MAIN.postDelayed(CLOUD_REFRESH,delay);
    }
    // Separate, bounded worker: no waiting for HTTPS on the local status
    // path and no requests for off-screen rows. All UI writes are rechecked
    // against the original holder binding on the main looper.
    private static void refreshCloud(){
        View root=listRoot.get();
        if(cloudReading||!active(root))return;
        ArrayList<Row> visibleRows=new ArrayList<>();
        for(Row row:rows.values()){
            View v=row.view.get();
            if(v!=null&&v.isShown()&&v.isAttachedToWindow()&&belongs(v,root))visibleRows.add(row);
        }
        if(visibleRows.isEmpty())return;
        // Stable ordering by session identity for fair rotation.
        visibleRows.sort((a,b)->a.id.compareTo(b.id));
        int count=Math.min(3,visibleRows.size()),start=Math.floorMod(cloudCursor,visibleRows.size());
        cloudCursor=(start+count)%visibleRows.size();
        ArrayList<Row> batch=new ArrayList<>();
        for(int i=0;i<count;i++)batch.add(visibleRows.get((start+i)%visibleRows.size()));
        cloudReading=true;cloudLast=SystemClock.elapsedRealtime();
        Context app=root.getContext().getApplicationContext();
        Thread worker=new Thread(()->{
            Map<Row,JSONObject> results=new IdentityHashMap<>(),storage=new IdentityHashMap<>();
            try{
                Map<String,HistoryImport.Entry> entries=new HashMap<>();
                for(HistoryImport.Entry e:HistoryImport.catalog(app))entries.put(e.id,e);
                for(Row row:batch){
                    HistoryImport.Entry e=entries.get(row.id);
                    if(e==null||!new File(row.path).getCanonicalPath().equals(e.path))continue;
                    try{storage.put(row,NativeCloudContent.request("library_status",e,null,0));}catch(Exception ignored){}
                    try{results.put(row,NativeCloudContent.request("list",e,null,0));}
                    catch(Exception ignored){}
                }
            }catch(Exception ignored){}
            MAIN.post(()->{
                try{
                    if(listRoot.get()!=root||!active(root))return;
                    for(Row row:batch){
                        View v=row.view.get();TextView t=row.label.get(),title=row.title.get();
                        if(v==null||t==null||title==null||rows.get(v)!=row||!belongs(v,root)||!v.isShown())continue;
                        JSONObject info=storage.get(row);
                        android.widget.ImageView icon=row.storageIcon.get();
                        if(icon!=null&&info!=null){
                            String state=info.optString("cloud_state");int cloud="complete".equals(state)||"mp3_ready".equals(state)?1:"deleted".equals(state)?0:-1;
                            // Reuse the original up/down indicator only. The independent OEM picture/tag icon is untouched.
                            RecordStorageGlyph glyph=new RecordStorageGlyph(new File(row.path).isFile(),cloud);
                            icon.setImageDrawable(glyph);icon.setVisibility(View.VISIBLE);row.appliedIcon=glyph;
                            icon.setContentDescription("本地录音；"+(cloud==1?"云端已同步":cloud==0?"云端已删除":"云端状态待确认"));
                        }else if(icon!=null&&row.appliedIcon!=null&&icon.getDrawable()==row.appliedIcon){icon.setImageDrawable(row.originalIcon);icon.setVisibility(row.originalIconVisibility);row.appliedIcon=null;}
                        JSONObject value=results.get(row);
                        if(value==null){
                            // Do not leave stale cloud title/overview after
                            // the binding becomes unavailable. Local data stays.
                            boolean had=row.cloudOverview;
                            if(had)row.restoreContent();
                            row.restoreTitle();
                            if(had&&row.localPreview)changed();
                            continue;
                        }
                        String name=value.optString("title").trim();
                        if(!name.isEmpty()){
                            if(row.appliedTitle==null||!row.appliedTitle.contentEquals(title.getText()))row.originalTitle=title.getText();
                            if(!name.contentEquals(title.getText()))title.setText(name);
                            row.appliedTitle=name;
                        }
                        String overview=value.optString("overview").trim();
                        if("done".equals(value.optString("summary_state"))&&!overview.isEmpty()){
                            if(row.applied==null||!row.applied.contentEquals(t.getText()))row.original=t.getText();
                            if(!overview.contentEquals(t.getText()))t.setText(overview);
                            row.applied=overview;row.cloudOverview=true;
                        }else if(row.cloudOverview){row.restoreContent();if(row.localPreview)changed();}
                    }
                }finally{cloudReading=false;scheduleCloud();}
            });
        },"SogouNativeListCloud");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
    private static Preview resolve(File queue,HistoryImport.Entry e,JSONObject agent)throws Exception{
        File job=HistoryImport.associated(queue,e);
        if(job!=null){
            File file=new File(job,"result.json"),bak=new File(file.getPath()+".bak");
            File actual=bak.isFile()?bak:file;
            if(actual.isFile()){
                String key=actual.getPath();Cached old=finished.get(key);
                if(old!=null&&old.size==actual.length()&&old.mtime==actual.lastModified())return old.preview;
                JSONObject r=HistoryImport.readJson(file);
                if(r==null)return null;
                boolean done="all_segments_confirmed".equals(r.optString("status"));
                Preview label=done?transcript(r.optString("transcript","")):status("转写失败");
                if(done){
                    JSONObject m=HistoryImport.readJson(new File(job,"history-source.json"));
                    if(m==null||!m.optString("normalized_sha256").equals(r.optString("input_sha256"))
                        ||m.optLong("normalized_samples",0)<=0||!job.getName().endsWith("-"+m.optString("normalized_sha256")))return null;
                }
                finished.put(key,new Cached(actual,label));return label;
            }
            JSONObject p=HistoryImport.readJson(new File(job,"progress.json"));
            if(p==null)return status("等待转写");
            String status=p.optString("status");
            if("running".equals(status))return status("转写中");
            if("waiting_for_idle".equals(status))return status("录音优先");
            if("power_deferred".equals(status)||"power_unavailable".equals(status))return status("电源保护");
            return status("等待转写");
        }
        if(agent!=null){
            JSONObject task=AutoDispatch.find(agent,e);
            if(task!=null)switch(task.optString("state")){
                case "pending_local":return status("等待转写");
                case "waiting_cloud":return status("等待云端");
                case "local_failed":return status("转写失败");
                case "duplicate_audio":return status("已有任务");
                // Never advertise completion if the corresponding result is absent.
                case "local_done":return status("结果待恢复");
                default:return null;
            }
        }
        return null;
    }
    private static final Set<String> marked=new HashSet<>();
    private static void marker(Context app,String id,int viewId,String preview){
        if(marked.size()>=128||!marked.add(id))return;
        // Diagnostic only; do not write any user content or OEM records.
        final String line;
        try{
            byte[] sum=java.security.MessageDigest.getInstance("SHA-256").digest(preview.getBytes("UTF-8"));
            StringBuilder hex=new StringBuilder();for(byte b:sum)hex.append(String.format(Locale.US,"%02x",b&255));
            line=id+" "+Integer.toHexString(viewId)+" "+android.os.Process.myPid()+" "+hex+"\n";
        }catch(Exception e){return;}
        Thread t=new Thread(()->{
            try(FileOutputStream out=new FileOutputStream(new File(app.getFilesDir(),"sogoupromise-asr-poc/list-v172-preview.log"),true)){
                out.write(line.getBytes("UTF-8"));
            }catch(IOException ignored){}
        },"SogouListMarker");t.setPriority(Thread.MIN_PRIORITY);t.start();
    }
}
