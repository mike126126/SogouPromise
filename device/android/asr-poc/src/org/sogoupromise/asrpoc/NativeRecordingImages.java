package org.sogoupromise.asrpoc;

import android.content.Context;
import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.util.AtomicFile;
import de.robv.android.xposed.*;
import org.json.JSONObject;
import java.io.*;
import java.lang.reflect.*;
import java.util.*;

/** Reconcile attachment groups through actual native DAO objects and only
 * after the verified parent sync. Native timing is preserved without guessing. */
final class NativeRecordingImages {
    private static final String PREFIX="com.sogou.iot.busi.scanner.db.";
    private static volatile Object groupDao,infoDao;
    private static Method findGroup,findPages,groupId;
    static void install(ClassLoader cl)throws Exception{
        Class<?> group=Class.forName(PREFIX+"PicGroup",false,cl);
        Class<?> gd=Class.forName(PREFIX+"PicGroupDao",false,cl),pd=Class.forName(PREFIX+"PicInfoDao",false,cl);
        Class<?> repository=Class.forName("com.sogou.iot.b1pro.launcher.repository.RecordPicUploadRepository",false,cl);
        Field g=repository.getDeclaredField("picGroupDao"),p=repository.getDeclaredField("picInfoDao");
        g.setAccessible(true);p.setAccessible(true);
        findGroup=gd.getMethod("getGroupBySessionIdInternal",String.class,long.class);
        findPages=pd.getMethod("getPicListInternal",String.class);
        groupId=group.getMethod("getGroupId");
        for(Constructor<?> constructor:repository.getDeclaredConstructors()){
            Class<?>[] types=constructor.getParameterTypes();
            if(types.length!=7||types[1]!=gd||types[2]!=pd)continue;
            XposedBridge.hookMethod(constructor,new XC_MethodHook(){
                @Override protected void afterHookedMethod(MethodHookParam param){
                    try{groupDao=g.get(param.thisObject);infoDao=p.get(param.thisObject);}catch(Exception ignored){}
                }
            });
        }
    }
    private static String owner(Context c,HistoryImport.Entry e)throws Exception{
        File f=c.getDatabasePath("b1pro.db");
        if(!f.isFile())throw new IOException("OEM DB unavailable");
        try(SQLiteDatabase db=SQLiteDatabase.openDatabase(f.getPath(),null,SQLiteDatabase.OPEN_READONLY|SQLiteDatabase.NO_LOCALIZED_COLLATORS);
            Cursor cur=db.rawQuery("SELECT userId,recognizePath FROM session WHERE sessionId=? AND inTrash=0 LIMIT 2",new String[]{e.id})){
            if(!db.isReadOnly()||!cur.moveToFirst())throw new IOException("No exact OEM recording");
            String user=cur.getString(0),path=cur.getString(1);
            if(user==null||path==null||!new File(path).getCanonicalPath().equals(e.path)||cur.moveToNext())
                throw new IOException("Ambiguous OEM recording ownership");
            return user;
        }
    }
    private static File receipt(Context c,HistoryImport.Entry e)throws Exception{
        File dir=new File(AutoDispatch.privateDir(c),"record-images-v1");
        if(!dir.isDirectory()&&!dir.mkdirs())throw new IOException("Image receipt directory unavailable");
        return new File(dir,CloudSpool.recordId(e)+".json");
    }
    static boolean reconcile(Context c,AutoDispatch.Guard guard)throws Exception{
        Object gd=groupDao,pd=infoDao;
        if(gd==null||pd==null)return false;
        boolean pending=false;
        for(HistoryImport.Entry e:CloudSpool.autoEntries(c)){
            guard.check();
            if(!"done".equals(CloudSpool.autoStatus(e).optString("phase")))continue;
            File f=receipt(c,e);
            JSONObject prior=HistoryImport.readJson(f);
            if(prior!=null&&CloudSpool.recordId(e).equals(prior.optString("record_id")))continue;
            try{
                Object group=findGroup.invoke(gd,owner(c,e),Long.parseLong(e.id));
                if(group==null)continue;
                Object rows=findPages.invoke(pd,(String)groupId.invoke(group));
                if(!(rows instanceof List)||((List<?>)rows).isEmpty())continue;
                NativeImageManifest manifest=NativeImageManifest.read(group,(List<?>)rows,Long.parseLong(e.id),guard);
                JSONObject result=NativeImageTransport.recording(manifest,e,guard);
                if(!"stored".equals(result.optString("state")))return true;
                JSONObject proof=new JSONObject().put("record_id",CloudSpool.recordId(e)).put("document_id",result.getString("document_id"));
                AtomicFile file=new AtomicFile(f);FileOutputStream out=file.startWrite();
                try{out.write(proof.toString().getBytes("UTF-8"));out.getFD().sync();file.finishWrite(out);}
                catch(Exception ex){file.failWrite(out);throw ex;}
                return true;
            }catch(Exception deferred){pending=true;}
        }
        return pending;
    }
}
