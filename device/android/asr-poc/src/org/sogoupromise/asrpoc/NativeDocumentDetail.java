package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.app.AlertDialog;
import android.os.*;
import android.view.*;
import android.widget.*;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

/** Original scanner fragment bridge. All data comes from the visible OEM
 * fragment. Missing or contradictory model/layout information fails closed.
 * Never scan the filesystem for a group or run OCR on a save event. */
final class NativeDocumentDetail {
    private static final String SCANNER="com.sogou.iot.busi.scanner.ui.";
    private static final String GROUP="com.sogou.iot.busi.scanner.db.PicGroup";
    private static final String PAGE="com.sogou.iot.busi.scanner.db.PicInfo";
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final Map<Object,Controller> controllers=new WeakHashMap<>();
    static void install(ClassLoader cl)throws Exception{
        // AndroidX lifecycle dispatch covers both camera completion and list
        // entry. The scanner's document-detail class was omitted by the old
        // audit name filter; bind only if the live page and data agree.
        try{NativeDocumentDeletion.install(cl);}catch(Throwable e){android.util.Log.w("SogouASRProbe","Native local document delete ABI unavailable");}
        Class<?> fragment=Class.forName("androidx.fragment.app.Fragment",false,cl);
        Method resume=fragment.getDeclaredMethod("performResume");
        Method destroy=fragment.getDeclaredMethod("performDestroyView");
        Method getView=fragment.getMethod("getView"),getActivity=fragment.getMethod("getActivity");
        XposedBridge.hookMethod(resume,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Object owner=p.thisObject;
                if(!owner.getClass().getName().startsWith(SCANNER))return;
                try{
                    Object v=getView.invoke(owner),a=getActivity.invoke(owner);
                    if(!(v instanceof ViewGroup)||!(a instanceof Activity))return;
                    Controller old=controllers.get(owner);
                    if(old!=null&&old.root==v){old.schedule();return;}
                    if(old!=null)old.close();
                    Controller c=new Controller(owner,(Activity)a,(ViewGroup)v);
                    controllers.put(owner,c);c.schedule();
                }catch(Throwable ignored){}
            }
        });
        // Replace the original gallery deletion dialog only when an exact
        // no-argument native entry point exists and the visible group matches.
        try{
            Class<?> gallery=Class.forName(SCANNER+"picmanage.PicGalleryFragment",false,cl);
            for(Method method:gallery.getDeclaredMethods())if(method.getName().equals("showDeleteDialog")&&method.getParameterTypes().length==0&&method.getReturnType()==void.class){
                XposedBridge.hookMethod(method,new XC_MethodHook(){
                    @Override protected void beforeHookedMethod(MethodHookParam p){Controller c=controllers.get(p.thisObject);if(c!=null&&c.bound!=null&&c.same(c.bound)){p.setResult(null);c.delete();}}
                });
            }
        }catch(Throwable ignored){}
        XposedBridge.hookMethod(destroy,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Controller old=controllers.remove(p.thisObject);if(old!=null)old.close();
            }
        });
    }
    private static Object call(Object o,String n)throws Exception{return o.getClass().getMethod(n).invoke(o);}
    private static String string(Object o,String n)throws Exception{
        Object v=call(o,n);return v instanceof String?(String)v:"";
    }
    private static final class Snapshot {
        final Object group;final List<?> pages;final String id,identity;
        Snapshot(Object g,List<?> p,String id,String identity){group=g;pages=new ArrayList<>(p);this.id=id;this.identity=identity;}
    }
    // Only directly held native objects, not arbitrary nested objects or
    // guesses based on timestamps. Require one unique ordered group/list pair.
    private static Snapshot snapshot(Object owner)throws Exception{
        Map<String,Object> groups=new LinkedHashMap<>();
        ArrayList<List<?>> lists=new ArrayList<>();
        for(Class<?> c=owner.getClass();c!=null&&c.getName().startsWith("com.sogou.");c=c.getSuperclass()){
            for(Field f:c.getDeclaredFields()){
                if(Modifier.isStatic(f.getModifiers()))continue;
                if(!GROUP.equals(f.getType().getName())&&!List.class.isAssignableFrom(f.getType()))continue;
                f.setAccessible(true);Object v=f.get(owner);if(v==null)continue;
                if(GROUP.equals(v.getClass().getName())){
                    String id=string(v,"getGroupId");if(!id.isEmpty())groups.put(id,v);
                }else if(v instanceof List)lists.add(new ArrayList<>((List<?>)v));
            }
        }
        if(groups.size()!=1)return null;
        Object group=groups.values().iterator().next();String id=string(group,"getGroupId");
        int count=((Number)call(group,"getPicNums")).intValue();
        if(id.length()>512||count<1||count>100)return null;
        Snapshot chosen=null;
        for(List<?> list:lists){
            if(list.size()!=count)continue;
            StringBuilder key=new StringBuilder(id);
            Set<String> seen=new HashSet<>();boolean valid=true;
            for(Object p:list){
                if(p==null||!PAGE.equals(p.getClass().getName())||!id.equals(string(p,"getGroupId"))){valid=false;break;}
                String pid=string(p,"getPicId"),path=string(p,"getPicPath");
                if(pid.isEmpty()||!seen.add(pid)||!path.endsWith("_doc.jpg")){valid=false;break;}
                key.append('\n').append(pid).append('\n').append(path);
            }
            if(!valid)continue;
            Snapshot s=new Snapshot(group,list,id,key.toString());
            if(chosen!=null&&!chosen.identity.equals(s.identity))return null;
            chosen=s;
        }
        return chosen;
    }
    private static void labels(View v,List<TextView> out){
        if(v.getVisibility()!=View.VISIBLE)return;
        if(v instanceof TextView)out.add((TextView)v);
        if(v instanceof ViewGroup){
            ViewGroup g=(ViewGroup)v;
            for(int i=0;i<g.getChildCount();i++)labels(g.getChildAt(i),out);
        }
    }
    private static View clickable(TextView t,View root){
        View v=t;
        for(int i=0;i<4&&v!=root;i++){
            if(v.isClickable()){
                List<TextView> found=new ArrayList<>();labels(v,found);
                int nonempty=0;for(TextView x:found)if(x.getText().length()>0)nonempty++;
                return nonempty==1?v:null;
            }
            if(!(v.getParent() instanceof View))return null;
            v=(View)v.getParent();
        }
        return null;
    }
    private static final class Controller {
        final Object owner;final Activity activity;final ViewGroup root;
        final Runnable tick=this::poll;
        volatile boolean closed;
        boolean working,scheduled,showRaw;
        long nextRefresh;
        Snapshot bound;
        TextView label,title,body,summaryTab,rawTab;
        CharSequence originalTitle;
        View button;
        LinearLayout content;
        volatile JSONObject result;
        Controller(Object owner,Activity activity,ViewGroup root){this.owner=owner;this.activity=activity;this.root=root;}
        boolean live(){return !closed&&!activity.isFinishing()&&!activity.isDestroyed()&&root.isAttachedToWindow()&&root.isShown();}
        void schedule(){if(!closed&&!scheduled){scheduled=true;MAIN.postDelayed(tick,500);}}
        void close(){closed=true;MAIN.removeCallbacks(tick);if(content!=null&&content.getParent() instanceof ViewGroup)((ViewGroup)content.getParent()).removeView(content);}
        void poll(){
            scheduled=false;if(closed)return;
            if(!live())return;
            try{
                Snapshot s=snapshot(owner);
                if(s==null){schedule();return;}
                if(bound!=null&&!bound.identity.equals(s.identity)){close();return;}
                if(bound==null){
                    List<TextView> all=new ArrayList<>();labels(root,all);
                    TextView found=null,heading=null;
                    String name=string(s.group,"getTitle");
                    for(TextView t:all){
                        if("提取文本".contentEquals(t.getText())){
                            if(found!=null){schedule();return;}found=t;
                        }
                        if(name.contentEquals(t.getText()))heading=heading==null?t:null;
                    }
                    if(found==null){schedule();return;}
                    View target=clickable(found,root);
                    if(target==null){schedule();return;}
                    bound=s;label=found;title=heading;originalTitle=title==null?null:title.getText().toString();button=target;
                    button.setOnClickListener(v->extract());
                    android.util.Log.i("SogouASRProbe","Native document extraction bound: "+owner.getClass().getName());
                }
                if(!working&&SystemClock.elapsedRealtime()>=nextRefresh){nextRefresh=SystemClock.elapsedRealtime()+10000;fetch(false);}
            }catch(Throwable ignored){}
            schedule();
        }
        void toast(String t){Toast.makeText(activity,t,Toast.LENGTH_SHORT).show();}
        boolean same(Snapshot s){
            try{Snapshot now=snapshot(owner);return live()&&now!=null&&s.identity.equals(now.identity);}
            catch(Exception e){return false;}
        }
        void delete(){
            if(working||bound==null||!same(bound))return;
            final Snapshot s=bound;
            NativeDocumentDeletion.show(activity,new NativeDocumentDeletion.Target(){
                @Override public String id(){return s.id;}
                @Override public boolean live(){return same(s);}
                @Override public NativeImageManifest manifest(AutoDispatch.Guard guard)throws Exception{return NativeImageManifest.read(s.group,s.pages,null,guard);}
                @Override public void changed(boolean local){if(local){close();return;}clearResult();nextRefresh=0;schedule();}
            });
        }
        void extract(){
            if(working||bound==null||!same(bound))return;
            if(result!=null&&"done".equals(result.optString("processing"))){
                renderResult();return;
            }
            if(result!=null&&"stored".equals(result.optString("state"))&&!"blocked".equals(result.optString("processing"))){fetch(false);return;}
            fetch(true);
        }
        void fetch(boolean extract){
            if(working||bound==null)return;
            final Snapshot s=bound;working=true;
            if(extract)label.setText("正在同步图片");
            Thread thread=new Thread(()->{
                JSONObject value=null;boolean error=false;
                try{
                    OemRecordingState recorder=new OemRecordingState();
                    AutoDispatch.Guard guard=()->{
                        if(closed||!PowerPolicy.allowed()||!recorder.read().idle())throw new IOException("Recording or power priority");
                    };
                    if(extract){
                        JSONObject old=result;
                        if(old!=null&&"blocked".equals(old.optString("processing")))value=NativeImageTransport.retry(s.id,guard);
                        else{
                            NativeImageManifest m=NativeImageManifest.read(s.group,s.pages,null,guard);
                            value=NativeImageTransport.extract(m,guard);
                        }
                    }else value=NativeImageTransport.detail(s.id,true,guard);
                }catch(Exception e){error=true;}
                final JSONObject out=value;final boolean failed=error;
                MAIN.post(()->{
                    working=false;if(!same(s))return;
                    if(out!=null){result=out;renderResult();}
                    else if(extract){clearResult();if(failed)toast("图片处理未完成，请检查网络或录音状态");}
                    nextRefresh=SystemClock.elapsedRealtime()+5000;schedule();
                });
            },"SogouNativeDoc");
            thread.setPriority(Thread.MIN_PRIORITY);thread.start();
        }
        void clearResult(){
            result=null;if(content!=null)content.setVisibility(View.GONE);if(body!=null)body.setText("");
            if(title!=null&&originalTitle!=null)title.setText(originalTitle);
            if(label!=null)label.setText("提取文本");
        }
        void renderResult(){
            if(result==null||label==null)return;
            String status=result.optString("processing"),state=result.optString("state");
            boolean done="done".equals(status);
            if("deleted".equals(state)||"deleting".equals(state)){
                clearResult();return;
            }
            if(done){
                label.setText("查看文本");
                if(title!=null&&!result.optString("smart_title").isEmpty())title.setText(result.optString("smart_title"));
                // New tabs are actual children of a verified vertical
                // native content container, never a floating overlay.
                if(content==null)attachContent();
                if(content!=null){content.setVisibility(View.VISIBLE);updateText();}
            }else{
                label.setText("blocked".equals(status)?"重试提取":"not_configured".equals(status)?"提取文本":
                    "stored".equals(state)?"正在提取文本":"提取文本");
            }
        }
        void attachContent(){
            if(!(button.getParent() instanceof LinearLayout))return;
            LinearLayout parent=(LinearLayout)button.getParent();
            if(parent.getOrientation()!=LinearLayout.VERTICAL)return;
            // The containing native layout must have a scroll ancestor and
            // other content before the extraction control.
            int index=parent.indexOfChild(button);
            boolean scroll=false;
            for(ViewParent p=parent.getParent();p instanceof View;p=p.getParent()){
                String name=p.getClass().getName();
                if(p instanceof ScrollView||name.endsWith("NestedScrollView")){scroll=true;break;}
                if(p==root)break;
            }
            if(index<=0||!scroll)return;
            content=new LinearLayout(activity);content.setOrientation(LinearLayout.VERTICAL);
            LinearLayout tabs=new LinearLayout(activity);tabs.setOrientation(LinearLayout.HORIZONTAL);
            summaryTab=new Button(activity);summaryTab.setText("智能总结");rawTab=new Button(activity);rawTab.setText("原文本");
            tabs.addView(summaryTab,new LinearLayout.LayoutParams(0,-2,1));
            tabs.addView(rawTab,new LinearLayout.LayoutParams(0,-2,1));
            summaryTab.setOnClickListener(v->{showRaw=false;updateText();});
            rawTab.setOnClickListener(v->{showRaw=true;updateText();});
            body=new TextView(activity);body.setTextIsSelectable(true);body.setTextSize(16);
            content.addView(tabs,new LinearLayout.LayoutParams(-1,-2));content.addView(body,new LinearLayout.LayoutParams(-1,-2));
            Button delete=new Button(activity);delete.setText("删除文档");delete.setOnClickListener(v->delete());content.addView(delete,new LinearLayout.LayoutParams(-1,-2));
            parent.addView(content,index,new LinearLayout.LayoutParams(-1,-2));
        }
        void updateText(){
            if(body==null||result==null)return;
            summaryTab.setSelected(!showRaw);rawTab.setSelected(showRaw);
            if(!showRaw){body.setText(result.optString("summary"));return;}
            JSONArray pages=result.optJSONArray("raw_pages");
            StringBuilder text=new StringBuilder();
            if(pages!=null)for(int i=0;i<pages.length();i++){if(i>0)text.append("\n\n");text.append(pages.optString(i));}
            body.setText(text);
        }
    }
}
