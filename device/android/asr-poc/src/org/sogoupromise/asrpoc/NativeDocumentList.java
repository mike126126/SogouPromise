package org.sogoupromise.asrpoc;

import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.widget.TextView;
import de.robv.android.xposed.*;
import org.json.JSONObject;
import java.lang.ref.WeakReference;
import java.lang.reflect.*;
import java.util.*;

/** Native two-column picture library: only replace the existing title label.
 * No new grid, automatic extraction, image decoding or OEM database writes. */
final class NativeDocumentList {
    private static final String ROOT="com.sogou.iot.busi.scanner.ui.picmanage.PicGroupListFragment";
    private static final String GROUP="com.sogou.iot.busi.scanner.db.PicGroup";
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final Map<TextView,Row> rows=new WeakHashMap<>();
    private static boolean working,scheduled;
    private static final Runnable REFRESH=()->{scheduled=false;refresh();};
    private static int cursor;
    private static final class Row {
        final WeakReference<TextView> label;
        final String group;
        final CharSequence original;
        String applied;
        Row(TextView t,String id){label=new WeakReference<>(t);group=id;original=t.getText();}
        void restore(){
            TextView t=label.get();
            if(t!=null&&applied!=null&&applied.contentEquals(t.getText()))t.setText(original);
            applied=null;
        }
    }
    static void install(ClassLoader cl)throws Exception{
        Class<?> adapter=Class.forName(ROOT+"$PicGroupListAdapter",false,cl),
            holder=Class.forName(ROOT+"$GroupListViewHolder",false,cl),
            group=Class.forName(GROUP,false,cl);
        Field data=adapter.getDeclaredField("listData");data.setAccessible(true);
        Method title=holder.getMethod("getTitle"),id=group.getMethod("getGroupId");
        Method bind=adapter.getDeclaredMethod("onBindViewHolder",holder,int.class);
        XposedBridge.hookMethod(bind,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                try{
                    TextView t=(TextView)title.invoke(p.args[0]);
                    Row old=rows.remove(t);if(old!=null)old.restore();
                }catch(Throwable ignored){}
            }
            @Override protected void afterHookedMethod(MethodHookParam p){
                try{
                    if(p.hasThrowable()||Looper.myLooper()!=Looper.getMainLooper())return;
                    Object value=data.get(p.thisObject);
                    int index=(Integer)p.args[1];
                    if(!(value instanceof List)||index<0||index>=((List<?>)value).size())return;
                    Object doc=((List<?>)value).get(index);
                    if(doc==null||!group.isInstance(doc))return;
                    String groupId=(String)id.invoke(doc);
                    TextView t=(TextView)title.invoke(p.args[0]);
                    if(t==null||groupId==null||groupId.isEmpty()||groupId.length()>512)return;
                    rows.put(t,new Row(t,groupId));schedule(500);
                }catch(Throwable ignored){}
            }
        });
    }
    private static boolean visible(Row r){
        TextView t=r.label.get();
        return t!=null&&t.isAttachedToWindow()&&t.isShown()&&t.getWindowVisibility()==View.VISIBLE&&rows.get(t)==r;
    }
    private static void schedule(long delay){
        if(!working&&!scheduled){scheduled=true;MAIN.postDelayed(REFRESH,delay);}
    }
    private static void refresh(){
        if(working)return;
        ArrayList<Row> list=new ArrayList<>();
        for(Row r:rows.values())if(visible(r))list.add(r);
        if(list.isEmpty())return;
        list.sort((a,b)->a.group.compareTo(b.group));
        int n=Math.min(3,list.size()),start=Math.floorMod(cursor,list.size());
        cursor=(start+n)%list.size();
        ArrayList<Row> batch=new ArrayList<>();for(int i=0;i<n;i++)batch.add(list.get((start+i)%list.size()));
        working=true;
        Thread worker=new Thread(()->{
            Map<Row,String> results=new IdentityHashMap<>();
            try{
                OemRecordingState recorder=new OemRecordingState();
                AutoDispatch.Guard guard=()->{
                    if(!PowerPolicy.allowed()||!recorder.read().idle())throw new java.io.IOException("Recording or power priority");
                };
                for(Row r:batch){
                    try{
                        guard.check();
                        JSONObject v=NativeImageTransport.detail(r.group,false,guard);
                        if("stored".equals(v.optString("state"))&&"done".equals(v.optString("processing"))){
                            String name=v.optString("smart_title").trim();if(!name.isEmpty())results.put(r,name);
                        }
                    }catch(Exception ignored){}
                }
            }finally{
                MAIN.post(()->{
                    try{
                        for(Row r:batch){
                            if(!visible(r))continue;
                            String name=results.get(r);
                            if(name==null){r.restore();continue;}
                            TextView t=r.label.get();
                            if(t!=null){t.setText(name);r.applied=name;}
                        }
                    }finally{working=false;schedule(20000);}
                });
            }
        },"SogouDocumentTitles");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
}
