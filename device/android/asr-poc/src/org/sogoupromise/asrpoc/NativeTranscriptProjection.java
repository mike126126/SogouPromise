package org.sogoupromise.asrpoc;

import android.app.Activity;
import android.os.Looper;
import android.widget.Toast;
import de.robv.android.xposed.*;
import org.json.*;
import java.io.IOException;
import java.lang.reflect.*;
import java.util.*;

/** Preview: feed confirmed offline segments to the native paragraph pipeline.
 * No writes to the OEM DB, transfer state, session or picture group. */
final class NativeTranscriptProjection {
    private static final String PREFIX="com.sogou.iot.b1pro.launcher.";
    private static final Map<Object,Projection> active=new WeakHashMap<>();
    private static Field sessionField,sentencesField,sessionIdField,listenerOwner;
    private static Method localUniqueId,sessionId,markChange,getView;
    private static Constructor<?> sentence;
    private static Object fullText,undefined;
    private static boolean ready;
    static void install(ClassLoader cl)throws Exception{
        Class<?> fragment=Class.forName(PREFIX+"ui.record.recorddetail.RecordDetailFragment",false,cl);
        Class<?> session=Class.forName(PREFIX+"db.Session",false,cl);
        Class<?> st=Class.forName(PREFIX+"db.SentenceType",false,cl);
        Class<?> non=Class.forName("sogou.parrot.record.v1.NonSpeechSoundType",false,cl);
        Class<?> s=Class.forName(PREFIX+"db.Sentence",false,cl);
        Class<?> paragraph=Class.forName(PREFIX+"api.Paragraph",false,cl);
        Class<?> listener=Class.forName(fragment.getName()+"$subtitleListener$1",false,cl);
        sessionField=field(fragment,"detailSession");
        sentencesField=field(fragment,"sentenceList");
        sessionIdField=field(fragment,"sessionId");
        listenerOwner=field(listener,"this$0");
        localUniqueId=session.getMethod("getLocalUniqueId");
        sessionId=session.getMethod("getSessionId");
        getView=fragment.getMethod("getView");
        markChange=fragment.getDeclaredMethod("markChangeGetParagraph");markChange.setAccessible(true);
        fullText=st.getField("FullText").get(null);
        undefined=non.getField("SET_UNDEFINED").get(null);
        sentence=s.getConstructor(int.class,int.class,int.class,long.class,String.class,long.class,long.class,
            String.class,String.class,String.class,String.class,int.class,int.class,int.class,String.class,String.class,
            st,non,non,int.class,String.class);
        // Synthetic rows are a read-only view; the OEM edit dialog expects
        // persisted sentence IDs. Prevent those actions for this view only.
        // Resolve every method before installing any projection.
        Method edit=listener.getDeclaredMethod("onEdit",paragraph);
        Method speaker=listener.getDeclaredMethod("onEditSpeaker",paragraph);
        XC_MethodHook noEdit=new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam param){
                try{
                    Object owner=listenerOwner.get(param.thisObject);
                    Projection projection=active.get(owner);
                    if(projection!=null&&projection.matchesOwner(owner)){
                        param.setResult(null);
                        Object view=getView.invoke(owner);
                        if(view instanceof android.view.View)
                            Toast.makeText(((android.view.View)view).getContext(),"本地原文为只读内容",Toast.LENGTH_SHORT).show();
                    }
                }catch(Throwable ignored){}
            }
        };
        XposedBridge.hookMethod(edit,noEdit);
        XposedBridge.hookMethod(speaker,noEdit);
        ready=true;
    }
    private static Field field(Class<?> c,String name)throws Exception{
        Field f=c.getDeclaredField(name);f.setAccessible(true);return f;
    }
    private static final class Projection {
        final Object session;
        final long sid;
        final String localId;
        final List<Object> rows;
        final Object original;
        Projection(Object session,long sid,String localId,List<Object> rows,Object original){
            this.session=session;this.sid=sid;this.localId=localId;this.rows=rows;this.original=original;
        }
        boolean matchesOwner(Object owner)throws Exception{
            Object current=sessionField.get(owner);
            return current==session&&sessionIdField.getLong(owner)==sid;
        }
    }
    static boolean isProjected(Object fragment){
        return active.containsKey(fragment);
    }
    static void clear(Object fragment){
        Projection previous=active.remove(fragment);
        if(previous!=null)try{
            if(sentencesField.get(fragment)==previous.rows)sentencesField.set(fragment,previous.original);
        }catch(Exception ignored){}
    }
    // All calls on main thread. Retain the original OEM list if it already
    // has text; the native pipeline owns any image-only paragraph objects.
    static boolean display(Object fragment,JSONObject report,String expectedId,long durationMs)throws Exception{
        if(!ready||Looper.myLooper()!=Looper.getMainLooper()||report==null)return false;
        Object session=sessionField.get(fragment);
        if(session==null)return false;
        long sid=((Number)sessionId.invoke(session)).longValue();
        String local=(String)localUniqueId.invoke(session);
        if(sid<=0||sid!=sessionIdField.getLong(fragment)||!Long.toString(sid).equals(expectedId)||
            local==null||local.isEmpty())return false;
        Projection previous=active.get(fragment);
        Object current=sentencesField.get(fragment);
        if(previous!=null){
            if(previous.matchesOwner(fragment)&&current==previous.rows)return true;
            clear(fragment);
            current=sentencesField.get(fragment);
        }
        if(current!=null&&(!(current instanceof List)||!((List<?>)current).isEmpty()))return false;
        if(!"all_segments_confirmed".equals(report.optString("status")))return false;
        JSONArray parts=report.optJSONArray("segments");
        if(parts==null||parts.length()==0||parts.length()>10000||durationMs<=0)return false;
        List<Object> rows=new ArrayList<>();
        StringBuilder joined=new StringBuilder();
        long endPrevious=-1;
        for(int i=0;i<parts.length();i++){
            JSONObject part=parts.getJSONObject(i);
            long start=part.optLong("start_ms",-1),end=part.optLong("end_ms",-1);
            if(!part.optBoolean("confirmed")||!part.optBoolean("cleanup_ok")||
                start<0||start<endPrevious||end<=start||end>durationMs+2000)return false;
            endPrevious=end;
            String text=part.getString("text");
            if(text.isEmpty())continue;
            if(text.trim().isEmpty()||text.length()>32000)return false;
            if(joined.length()>0)joined.append('\n');joined.append(text);
            // Constructor order verified against the OEM declaration and
            // existing Guard implementation. UUID is view-only identity.
            rows.add(sentence.newInstance(0,rows.size()+1,0,sid,local,start,end,"",text,"",text,0,0,0,"","",
                fullText,undefined,undefined,0,UUID.randomUUID().toString()));
        }
        if(rows.isEmpty()||!joined.toString().equals(report.optString("transcript")))return false;
        Projection projection=new Projection(session,sid,local,rows,current);
        active.put(fragment,projection);
        try{
            sentencesField.set(fragment,rows);
            // The OEM fragment assembles native paragraphs, images and
            // playback anchors. No alternate ScrollView or text overlay.
            markChange.invoke(fragment);
            return true;
        }catch(Exception e){clear(fragment);throw e;}
    }
}
