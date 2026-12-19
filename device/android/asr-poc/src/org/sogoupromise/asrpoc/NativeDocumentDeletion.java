package org.sogoupromise.asrpoc;

import android.app.*;
import android.os.*;
import android.widget.Toast;
import de.robv.android.xposed.*;
import org.json.JSONObject;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;
import java.util.concurrent.*;

/** Native independent document deletion. The OEM's explicitly local
 * repository method owns database and JPEG cleanup. Never unlink files
 * ourselves or use the retired OEM remote-delete method. */
final class NativeDocumentDeletion {
    private static final String DB="com.sogou.iot.busi.scanner.db.";
    private static volatile Object repository;
    private static Field groupField,pageField;
    private static Method groups,pages,remove,throwOnFailure;
    private static Class<?> continuation;
    private static Object emptyContext,suspended;
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final Set<String> active=new HashSet<>();
    interface Target {
        String id();
        boolean live();
        NativeImageManifest manifest(AutoDispatch.Guard guard)throws Exception;
        void changed(boolean local);
    }
    static void install(ClassLoader cl)throws Exception{
        Class<?> repo=Class.forName("com.sogou.iot.busi.scanner.repository.PicGroupListRepository",false,cl);
        Class<?> gd=Class.forName(DB+"PicGroupDao",false,cl),pd=Class.forName(DB+"PicInfoDao",false,cl);
        groupField=repo.getDeclaredField("picGroupDao");groupField.setAccessible(true);
        pageField=repo.getDeclaredField("picInfoDao");pageField.setAccessible(true);
        groups=gd.getMethod("getGroupInfoInternal",String.class);
        pages=pd.getMethod("getPicListInternal",String.class);
        continuation=Class.forName("kotlin.coroutines.Continuation",false,cl);
        emptyContext=Class.forName("kotlin.coroutines.EmptyCoroutineContext",false,cl).getField("INSTANCE").get(null);
        Class<?> marker=Class.forName("kotlin.coroutines.intrinsics.CoroutineSingletons",false,cl);
        suspended=marker.getField("COROUTINE_SUSPENDED").get(null);
        throwOnFailure=Class.forName("kotlin.ResultKt",false,cl).getMethod("throwOnFailure",Object.class);
        remove=repo.getDeclaredMethod("delLocalGroup",String.class,continuation);remove.setAccessible(true);
        for(Constructor<?> c:repo.getDeclaredConstructors()){
            Class<?>[] types=c.getParameterTypes();
            if(types.length!=7||types[2]!=gd||types[3]!=pd)continue;
            XposedBridge.hookMethod(c,new XC_MethodHook(){
                @Override protected void afterHookedMethod(MethodHookParam p){repository=p.thisObject;}
            });
        }
    }
    private static String str(Object o,String name)throws Exception{return (String)o.getClass().getMethod(name).invoke(o);}
    private static void verifyBefore(Object repo,NativeImageManifest m,AutoDispatch.Guard guard)throws Exception{
        Object gd=groupField.get(repo),pd=pageField.get(repo);
        Object rows=groups.invoke(gd,m.groupId);
        if(!(rows instanceof List)||((List<?>)rows).size()!=1)throw new IOException("原厂文档归属尚未确认");
        Object group=((List<?>)rows).get(0);
        if(!m.groupId.equals(str(group,"getGroupId")))throw new IOException("文档身份已变化");
        Object list=pages.invoke(pd,m.groupId);
        if(!(list instanceof List))throw new IOException("原厂图片列表不可用");
        NativeImageManifest fresh=NativeImageManifest.read(group,(List<?>)list,null,guard);
        if(fresh.pages.size()!=m.pages.size())throw new IOException("图片数量已变化");
        Map<String,String> expected=new HashMap<>();for(NativeImageManifest.Page p:m.pages)expected.put(p.id,p.relativePath+"\n"+p.sha256);
        for(NativeImageManifest.Page p:fresh.pages)if(!(p.relativePath+"\n"+p.sha256).equals(expected.get(p.id)))throw new IOException("原图已变化");
    }
    private static void removeLocal(Object repo,NativeImageManifest m,AutoDispatch.Guard guard)throws Exception{
        verifyBefore(repo,m,guard);guard.check();
        CountDownLatch done=new CountDownLatch(1);
        java.util.concurrent.atomic.AtomicReference<Throwable> failed=new java.util.concurrent.atomic.AtomicReference<>();
        Object callback=Proxy.newProxyInstance(continuation.getClassLoader(),new Class<?>[]{continuation},(p,method,args)->{
            switch(method.getName()){
                case "getContext":return emptyContext;
                case "resumeWith":
                    try{throwOnFailure.invoke(null,args[0]);}catch(Throwable e){failed.set(e);}finally{done.countDown();}
                    return null;
                case "toString":return "SogouDocumentDeleteContinuation";
                case "hashCode":return System.identityHashCode(p);
                case "equals":return p==args[0];
                default:return null;
            }
        });
        Object value=remove.invoke(repo,m.groupId,callback);
        if(value==suspended){if(!done.await(45,TimeUnit.SECONDS)||failed.get()!=null)throw new IOException("原厂删除尚未确认");}
        else throwOnFailure.invoke(null,value);
        Object gd=groupField.get(repo),pd=pageField.get(repo);
        Object remaining=groups.invoke(gd,m.groupId),remainingPages=pages.invoke(pd,m.groupId);
        if(!(remaining instanceof List)||!((List<?>)remaining).isEmpty()||!(remainingPages instanceof List)||!((List<?>)remainingPages).isEmpty())
            throw new IOException("原厂文档仍存在，未确认本地删除");
        File root=android.os.Environment.getExternalStorageDirectory().getCanonicalFile();
        for(NativeImageManifest.Page p:m.pages){
            File f=new File(root,p.relativePath).getCanonicalFile();
            if(!p.relativePath.equals(OemImagePath.relative(root,f,false))||f.exists())throw new IOException("原图仍存在，未确认本地删除");
        }
    }
    static void show(Activity a,Target t){
        if(!t.live()||active.contains(t.id()))return;
        String[] opts={"仅删除本地（保留云端）","仅删除云端（保留本地）","同时删除本地和云端"};
        new AlertDialog.Builder(a).setTitle("删除图片文档").setItems(opts,(d,n)->{
            String message=n==0?"删除本机的原厂文档与图片，保留云端。未同步的文档可能失去唯一副本。":
                n==1?"删除云端原图、原文本与智能总结，保留本机图片。":
                "先验证并删除原厂本地文档，再删除云端；无法确认本地删除时不删除云端。";
            new AlertDialog.Builder(a).setTitle(opts[n]).setMessage(message).setNegativeButton("取消",null)
                .setPositiveButton("确定",(dd,w)->run(a,t,n)).show();
        }).setNegativeButton("取消",null).show();
    }
    private static void run(Activity a,Target t,int mode){
        if(!t.live()||!active.add(t.id()))return;
        final String id=t.id();
        Thread worker=new Thread(()->{
            boolean local=false;String message;
            try{
                OemRecordingState recorder=new OemRecordingState();
                AutoDispatch.Guard guard=()->{if(!PowerPolicy.allowed()||!recorder.read().idle())throw new IOException("录音或电源保护中");};
                guard.check();
                if(mode==1){
                    JSONObject result=NativeImageTransport.deleteCloud(id,guard);
                    if(!"deleted".equals(result.optString("state")))throw new IOException("云端删除未确认");
                    message="云端已删除，本机保留";
                }else{
                    Object repo=repository;if(repo==null)throw new IOException("原厂本地删除接口尚未就绪");
                    NativeImageManifest m=t.manifest(guard);
                    if(!id.equals(m.groupId))throw new IOException("文档身份已变化");
                    if(mode==2){
                        JSONObject state=NativeImageTransport.detail(id,false,guard);
                        if(!"stored".equals(state.optString("state"))&&!"deleted".equals(state.optString("state")))throw new IOException("云端状态未确认，未删除任何文件");
                    }
                    removeLocal(repo,m,guard);local=true;
                    if(mode==2){
                        JSONObject state=NativeImageTransport.deleteCloud(id,guard);
                        if(!"deleted".equals(state.optString("state")))throw new IOException("本地已删除，云端删除未确认");
                        message="本地和云端均已删除";
                    }else message="本地已删除，云端保留";
                }
            }catch(Exception e){message=local?"本地已移除；云端结果未确认":e.getMessage()==null?"删除未确认":e.getMessage();}
            final boolean removed=local;final String status=message;
            MAIN.post(()->{active.remove(id);t.changed(removed);Toast.makeText(a.getApplicationContext(),status,Toast.LENGTH_LONG).show();});
        },"SogouDocumentDelete");worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
}
