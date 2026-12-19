package org.sogoupromise.asrpoc;

import android.app.*;
import android.os.Bundle;
import android.view.*;
import android.widget.TextView;
import de.robv.android.xposed.*;
import java.lang.reflect.Method;
import java.util.*;

/** Only the verified E2 SettingFragment. No logout, OEM account or DB mutation. */
final class NativeProfileUi {
    private static final String CLASS="com.sogou.iot.b1pro.launcher.ui.setting.SettingFragment";
    private static final Set<String> REMOVE=new HashSet<>(Arrays.asList("意见反馈","使用指南","产品保修","退出登录"));
    private static final Set<String> KEEP=new HashSet<>(Arrays.asList("网络和连接","网络与连接","翻译设置","通用设置","多端同步","关于我们","关于搜狗之约"));
    static void install(ClassLoader cl)throws Exception{
        Class<?> f=Class.forName(CLASS,false,cl);
        Method getView=f.getMethod("getView"),getActivity=f.getMethod("getActivity");
        XC_MethodHook hook=new XC_MethodHook(){
            @Override protected void afterHookedMethod(MethodHookParam param){
                try{
                    View root=(View)getView.invoke(param.thisObject);
                    Activity a=(Activity)getActivity.invoke(param.thisObject);
                    if(root==null||a==null)return;
                    apply(root,a);
                }catch(Throwable ignored){}
            }
        };
        XposedBridge.hookMethod(f.getDeclaredMethod("onViewCreated",View.class,Bundle.class),hook);
        XposedBridge.hookMethod(f.getDeclaredMethod("updateNotLoginUI"),hook);
        for(Method m:f.getDeclaredMethods())
            if(("updateLoginUI".equals(m.getName())&&m.getParameterTypes().length==1)||
                ("refreshUserInfo".equals(m.getName())&&m.getParameterTypes().length==4))
                XposedBridge.hookMethod(m,hook);
    }
    private static void collect(View v,List<TextView> out){
        if(v instanceof TextView)out.add((TextView)v);
        if(v instanceof ViewGroup){
            ViewGroup g=(ViewGroup)v;
            for(int i=0;i<g.getChildCount();i++)collect(g.getChildAt(i),out);
        }
    }
    private static String label(TextView v){return v.getText().toString().trim();}
    // Never hide a container that also holds another menu item. Only use a
    // known clickable OEM row; no geometry guesses or full-layout replacement.
    private static View row(TextView t,View root){
        View v=t;
        while(v!=root){
            if(v.isClickable()){
                List<TextView> inside=new ArrayList<>();collect(v,inside);
                int known=0;
                for(TextView x:inside)if(KEEP.contains(label(x))||REMOVE.contains(label(x)))known++;
                if(known==1)return v;
                return null;
            }
            if(!(v.getParent() instanceof View))break;
            v=(View)v.getParent();
        }
        return null;
    }
    private static void apply(View root,Activity a){
        List<TextView> all=new ArrayList<>();collect(root,all);
        // Verify page identity independently of the hook, including the
        // replacement multi-device synchronization page entry.
        boolean network=false,sync=false;
        for(TextView t:all){String x=label(t);network|=x.equals("网络和连接")||x.equals("网络与连接");sync|=x.equals("多端同步");}
        if(!network||!sync)return;
        for(TextView t:all){
            String x=label(t);
            if(REMOVE.contains(x)){
                View v=row(t,root);
                if(v!=null)v.setVisibility(View.GONE);
            }else if(x.equals("关于我们")||x.equals("关于搜狗之约")){
                View v=row(t,root);
                if(v!=null){
                    t.setText("关于搜狗之约");
                    v.setOnClickListener(w->new AlertDialog.Builder(a)
                        .setTitle("搜狗之约 · SogouPromise")
                        .setMessage("一个独立、非营利的开源项目，让停服的搜狗录音笔继续服务于用户。支持自部署云端、录音同步与 AI 整理。\n\n项目并非搜狗官方服务。\nGitHub: mike126126/SogouPromise")
                        .setPositiveButton("确定",null).show());
                }
            }
        }
        // Find the original account card by both visible account indicators.
        // If the OEM changes its structure, leave it alone rather than
        // accidentally hiding networking or the whole scroll container.
        for(TextView t:all){
            if(!label(t).contains("云存储服务剩余"))continue;
            View v=t;
            for(int depth=0;depth<6&&v!=root;depth++){
                List<TextView> inside=new ArrayList<>();collect(v,inside);
                boolean user=false,menu=false;
                for(TextView x:inside){
                    String s=label(x);
                    user|=s.matches("用户\\s*[0-9]+");
                    menu|=KEEP.contains(s)||REMOVE.contains(s)||"个人中心".equals(s);
                }
                if(menu)break;
                if(user){v.setVisibility(View.GONE);break;}
                if(!(v.getParent() instanceof View))break;
                v=(View)v.getParent();
            }
        }
    }
}
