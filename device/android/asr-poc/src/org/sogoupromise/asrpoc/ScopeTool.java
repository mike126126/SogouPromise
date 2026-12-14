package org.sogoupromise.asrpoc;

import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.os.Process;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.util.*;
import java.util.zip.ZipFile;

/** Root-only, explicit operator invocation for stock LSPosed 1.9.2 (7024).
 * Uses SQLite transactions, never replaces the live database or WAL. */
public final class ScopeTool {
    private static final String PKG="org.sogoupromise.asrpoc";
    private static final String DB="/data/adb/lspd/config/modules_config.db";
    public static void main(String[] args) {
        try {
            if(Process.myUid()!=0 || args.length!=2) throw new IOException("Root and APK path and OEM package required");
            String apk=args[0], oem=args[1];
            if(!oem.equals("com.sogou.iot.dolphin.launcher") && !oem.equals("com.sogou.iot.b1pro.launcher"))
                throw new IOException("Unsupported OEM");
            if(!apk.startsWith("/data/app/") || !apk.endsWith("/base.apk") || !new File(apk).isFile())
                throw new IOException("Unexpected APK path");
            try(ZipFile z=new ZipFile(apk)){
                if(z.getEntry("assets/xposed_init")==null)throw new IOException("Not a legacy module");
            }
            Properties p=new Properties();
            try(FileInputStream f=new FileInputStream("/data/adb/modules/zygisk_lsposed/module.prop")){p.load(f);}
            if(!"7024".equals(p.getProperty("versionCode")) || !p.getProperty("version","").contains("1.9.2"))
                throw new IOException("Unsupported LSPosed version");
            Set<String> wanted=new TreeSet<>(Arrays.asList(oem+":0",PKG+":0"));
            try(SQLiteDatabase db=SQLiteDatabase.openDatabase(DB,null,SQLiteDatabase.OPEN_READONLY)){
                checkSchema(db);
                JSONObject before=snapshot(db);
                if(matches(before,apk,wanted)){
                    System.out.println("PASS: existing LSPosed configuration correct; no write");
                    return;
                }
            }
            // Explicitly scoped fallback: daemon cache refresh requires reboot.
            // The caller must not run the Manager concurrently.
            try(SQLiteDatabase db=SQLiteDatabase.openDatabase(DB,null,SQLiteDatabase.OPEN_READWRITE)){
                checkSchema(db);
                db.beginTransactionNonExclusive();
                try{
                    JSONObject before=snapshot(db);
                    if(!matches(before,apk,wanted)){
                        File backupDir=new File("/data/adb/sogoupromise-scope-backups");
                        if(!backupDir.isDirectory()&&!backupDir.mkdir())throw new IOException("Backup directory");
                        backupDir.setReadable(false,false);backupDir.setWritable(false,false);backupDir.setExecutable(false,false);
                        backupDir.setReadable(true,true);backupDir.setWritable(true,true);backupDir.setExecutable(true,true);
                        File backup=File.createTempFile("scope-", ".json",backupDir);
                        backup.setReadable(false,false);backup.setWritable(false,false);
                        backup.setReadable(true,true);backup.setWritable(true,true);
                        try(FileOutputStream out=new FileOutputStream(backup)){
                            out.write(before.toString(2).getBytes("UTF-8"));out.getFD().sync();
                        }
                        db.execSQL("INSERT OR IGNORE INTO modules(module_pkg_name,apk_path,enabled) VALUES(?,?,1)",new Object[]{PKG,apk});
                        db.execSQL("UPDATE modules SET apk_path=?,enabled=1 WHERE module_pkg_name=?",new Object[]{apk,PKG});
                        JSONObject row=snapshot(db);
                        int mid=row.getInt("mid");
                        db.execSQL("DELETE FROM scope WHERE mid=?",new Object[]{mid});
                        for(String target:Arrays.asList(oem,PKG))
                            db.execSQL("INSERT INTO scope(mid,app_pkg_name,user_id) VALUES(?,?,0)",new Object[]{mid,target});
                        if(!matches(snapshot(db),apk,wanted))throw new IOException("Scope verification failed");
                        System.out.println("Previous module rows backed up: "+backup);
                    }
                    db.setTransactionSuccessful();
                }finally{db.endTransaction();}
                if(!matches(snapshot(db),apk,wanted))throw new IOException("Committed scope verification failed");
            }
            System.out.println("PASS: LSPosed module enabled and scope configured; reboot required");
        }catch(Throwable e){System.err.println("FAIL: "+e);System.exit(1);}
    }
    private static void checkSchema(SQLiteDatabase db)throws IOException{
        checkColumns(db,"modules",new String[]{"mid","module_pkg_name","apk_path","enabled"});
        checkColumns(db,"scope",new String[]{"mid","app_pkg_name","user_id"});
    }
    private static void checkColumns(SQLiteDatabase db,String table,String[] expected)throws IOException{
        Set<String> actual=new TreeSet<>();
        try(Cursor c=db.rawQuery("PRAGMA table_info("+table+")",null)){
            while(c.moveToNext())actual.add(c.getString(c.getColumnIndexOrThrow("name")));
        }
        if(!actual.equals(new TreeSet<>(Arrays.asList(expected))))throw new IOException("Unexpected schema: "+table);
    }
    private static JSONObject snapshot(SQLiteDatabase db)throws Exception{
        JSONObject row=new JSONObject().put("package",PKG);
        JSONArray scopes=new JSONArray();row.put("scopes",scopes);
        try(Cursor c=db.rawQuery("SELECT mid,apk_path,enabled FROM modules WHERE module_pkg_name=?",new String[]{PKG})){
            if(!c.moveToFirst())return row.put("exists",false);
            int mid=c.getInt(0);
            row.put("exists",true).put("mid",mid).put("apk_path",c.getString(1)).put("enabled",c.getInt(2));
            if(c.moveToNext())throw new IOException("Duplicate module");
            try(Cursor s=db.rawQuery("SELECT app_pkg_name,user_id FROM scope WHERE mid=?",new String[]{String.valueOf(mid)})){
                while(s.moveToNext())scopes.put(s.getString(0)+":"+s.getInt(1));
            }
        }
        return row;
    }
    private static boolean matches(JSONObject row,String apk,Set<String> wanted)throws Exception{
        if(!row.optBoolean("exists")||row.optInt("enabled")!=1||!apk.equals(row.optString("apk_path")))return false;
        Set<String> actual=new TreeSet<>();
        JSONArray scopes=row.getJSONArray("scopes");
        for(int i=0;i<scopes.length();i++)actual.add(scopes.getString(i));
        return actual.equals(wanted)&&scopes.length()==wanted.size();
    }
}
