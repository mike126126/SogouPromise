package org.sogoupromise.asrpoc;

import android.content.Context;
import android.os.Looper;
import android.util.Log;
import de.robv.android.xposed.XC_MethodHook;
import de.robv.android.xposed.XposedBridge;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * E2 UI-only preview. The OEM showContentLay() branch at dex2 0x021f
 * hides record_text_listView when NetWorkExKt.isNetWorkAvailable is false.
 * Preserve all engine state, actual network state and other callers.
 */
final class OfflineLiveUi {
    private static final String TAG="SogouOfflineLive";
    private static final String FRAGMENT="com.sogou.iot.b1pro.launcher.ui.main.MainFragment";
    private static final String NETWORK="com.sogou.iot.arch.ex.NetWorkExKt";
    private static final ThreadLocal<Integer> DEPTH=new ThreadLocal<>();
    private static final AtomicBoolean INSTALLED=new AtomicBoolean();
    private static final AtomicBoolean APPLIED=new AtomicBoolean();

    static void install(ClassLoader cl)throws Exception{
        if(INSTALLED.get())return;
        Class<?> fragment=Class.forName(FRAGMENT,false,cl);
        Class<?> network=Class.forName(NETWORK,false,cl);
        Method layout=fragment.getDeclaredMethod("showContentLay");
        Method available=network.getDeclaredMethod("isNetWorkAvailable",Context.class);
        if(layout.getReturnType()!=void.class||Modifier.isStatic(layout.getModifiers())
            ||available.getReturnType()!=boolean.class||!Modifier.isStatic(available.getModifiers()))
            throw new IllegalStateException("Unexpected OEM method signatures");
        // Install the helper hook first. It is inert until a scoped layout hook runs.
        XposedBridge.hookMethod(available,new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam p){
                Integer depth=DEPTH.get();
                if(!INSTALLED.get()||depth==null||depth<=0||Looper.myLooper()!=Looper.getMainLooper())return;
                if(!Boolean.FALSE.equals(p.getResult()))return; // Includes throwing/null results.
                // Fail closed if a nested unrelated OEM caller is encountered.
                boolean direct=false;
                for(StackTraceElement frame:Thread.currentThread().getStackTrace()){
                    String name=frame.getClassName();
                    if(NETWORK.equals(name))continue;
                    if(FRAGMENT.equals(name)&&"showContentLay".equals(frame.getMethodName())){direct=true;break;}
                    if(name.startsWith("com.sogou."))break;
                }
                if(!direct)return;
                p.setResult(Boolean.TRUE);
                if(APPLIED.compareAndSet(false,true))Log.i(TAG,"OFFLINE_LAYOUT_GATE_APPLIED=1");
            }
        });
        XposedBridge.hookMethod(layout,new XC_MethodHook(){
            @Override protected void beforeHookedMethod(MethodHookParam p){
                Integer d=DEPTH.get();DEPTH.set(d==null?1:d+1);
            }
            @Override protected void afterHookedMethod(MethodHookParam p){
                Integer d=DEPTH.get();if(d==null||d<=1)DEPTH.remove();else DEPTH.set(d-1);
            }
        });
        INSTALLED.set(true);
        Log.i(TAG,"OFFLINE_LAYOUT_HOOK_INSTALLED=1");
    }
    private OfflineLiveUi(){}
}
