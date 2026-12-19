package org.sogoupromise.asrpoc;

import android.app.*;
import android.content.*;
import android.os.*;
import android.widget.Toast;
import java.io.*;
import java.util.*;
import org.json.JSONObject;

/** Shared three-choice dialog. OEM local deletion remains the OEM action,
 * never a guessed DAO mutation or filesystem unlink. Both-copy deletion
 * waits for observed local absence before issuing the cloud tombstone. */
final class NativeRecordDeletion {
    interface Target {
        HistoryImport.Entry resolve() throws Exception;
        boolean live();
        void nativeConfirmation() throws Exception;
    }
    private static final Handler MAIN=new Handler(Looper.getMainLooper());
    private static final Set<String> active=new HashSet<>();
    static Activity activity(Context c){
        for(int i=0;i<8&&c!=null;i++){
            if(c instanceof Activity)return (Activity)c;
            if(!(c instanceof ContextWrapper))break;
            c=((ContextWrapper)c).getBaseContext();
        }
        return null;
    }
    private static void toast(Context c,String s){Toast.makeText(c.getApplicationContext(),s,Toast.LENGTH_LONG).show();}
    private static boolean idle(){
        try{return PowerPolicy.allowed()&&new OemRecordingState().read().idle();}catch(Exception e){return false;}
    }
    static void show(Activity a,Target target){
        if(a==null||a.isFinishing()||!target.live())return;
        String[] options={"仅删除本地（保留云端）","仅删除云端（保留本地）","同时删除本地和云端"};
        new AlertDialog.Builder(a).setTitle("删除录音")
            .setItems(options,(d,n)->{
                if(!target.live())return;
                String message=n==0?"将使用原厂本地删除确认。若尚未同步，可能失去唯一副本。":
                    n==1?"删除自部署服务器上的录音、逐字稿、总结和关联图片。本机不变。":
                    "先通过原厂确认删除本地，核实所有原始文件已移除后，再删除云端。若任一步失败，保留尚未删除的一端。";
                new AlertDialog.Builder(a).setTitle(options[n]).setMessage(message)
                    .setNegativeButton("取消",null).setPositiveButton("确定",(dd,w)->run(a,target,n)).show();
            }).setNegativeButton("取消",null).show();
    }
    private static boolean missing(Context app,HistoryImport.Entry e,List<File> originals)throws Exception{
        for(HistoryImport.Entry row:HistoryImport.catalog(app))if(row.id.equals(e.id))return false;
        for(File file:originals)if(file.exists())return false;
        return true;
    }
    private static void run(Activity a,Target target,int mode){
        if(!target.live()||!idle()){toast(a,"录音或电源保护中，暂不能删除");return;}
        Context app=a.getApplicationContext();
        Thread worker=new Thread(()->{
            try{
                HistoryImport.Entry e=target.resolve();
                if(e==null)throw new IOException("录音已变化");
                String key=CloudSpool.recordId(e);
                JSONObject status=null;
                try{status=NativeCloudContent.request("library_status",e,null,0);}catch(Exception ignored){}
                final JSONObject initial=status;
                if(mode==1){
                    if(initial==null)throw new IOException("尚未确认云端录音，不能执行云端删除");
                    JSONObject v=NativeCloudContent.request("delete_cloud",e,null,0);
                    MAIN.post(()->{NativeListStatus.changed();toast(app,v.optBoolean("cleanup_pending")?"云端已标记删除，存储清理中":"云端已删除，本机保留");});return;
                }
                if(mode==2&&(initial==null||(!"complete".equals(initial.optString("cloud_state"))&&!"mp3_ready".equals(initial.optString("cloud_state"))&&!"deleted".equals(initial.optString("cloud_state")))))
                    throw new IOException("云端副本尚未确认，未删除任何文件");
                // Snapshot exact original files, including all native pictures.
                // If DAO evidence is missing, local-only still uses OEM dialog,
                // but no cloud or status mutation is attempted afterwards.
                List<File> originals=null;
                try{originals=NativeRecordingImages.localOriginals(app,e);}catch(Exception ignored){}
                if(mode==2&&originals==null)throw new IOException("尚不能确认全部本地原始文件，未执行双端删除");
                final List<File> expected=originals;
                MAIN.post(()->{
                    if(!target.live()||!idle())return;
                    if(!active.add(key)){toast(app,"此录音已有删除操作");return;}
                    try{target.nativeConfirmation();}
                    catch(Exception ex){active.remove(key);toast(app,"原厂删除入口暂不可用");return;}
                    if(expected==null||initial==null){active.remove(key);return;}
                    Thread verify=new Thread(()->{
                        try{
                            // OEM confirmation may be cancelled. A timeout
                            // never turns cancellation into a cloud delete.
                            for(int i=0;i<30;i++){
                                Thread.sleep(2000);
                                if(!idle())return;
                                if(!missing(app,e,expected))continue;
                                JSONObject local=NativeCloudContent.request("report_absent",e,null,0);
                                if(!"absent".equals(local.optString("local_state")))return;
                                if(mode==2){
                                    JSONObject result=NativeCloudContent.request("delete_cloud",e,null,0);
                                    MAIN.post(()->toast(app,result.optBoolean("cleanup_pending")?"本地已移除，云端清理中":"本地与云端均已删除"));
                                }else MAIN.post(()->toast(app,"本地已删除，云端保留"));
                                return;
                            }
                        }catch(Exception ex){MAIN.post(()->toast(app,"未确认双端状态，请检查云端与本地"));}
                        finally{MAIN.post(()->{active.remove(key);NativeListStatus.changed();});}
                    },"SogouDeleteVerify");verify.setPriority(Thread.MIN_PRIORITY);verify.start();
                });
            }catch(Exception ex){MAIN.post(()->toast(app,ex.getMessage()==null?"删除操作未完成":ex.getMessage()));}
        },"SogouDeleteChoice");
        worker.setPriority(Thread.MIN_PRIORITY);worker.start();
    }
}
