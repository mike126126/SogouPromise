package org.sogoupromise.asrpoc;

import android.os.Environment;
import java.io.*;
import java.lang.reflect.Method;
import java.security.MessageDigest;
import java.util.*;

/** Read existing OEM PicGroup/PicInfo instances, never infer membership from
 * filenames. The caller supplies the actual ordered OEM page list.
 * This stage does not upload or delete anything. */
final class NativeImageManifest {
    private static final String GROUP="com.sogou.iot.busi.scanner.db.PicGroup",
        PIC="com.sogou.iot.busi.scanner.db.PicInfo";
    static final class Page {
        final String id,relativePath,sha256;
        final long size,mtime,markTime;
        final int ordinal;
        Page(String i,String p,String hash,long n,long modified,long mark,int index){
            id=i;relativePath=p;sha256=hash;size=n;mtime=modified;markTime=mark;ordinal=index;
        }
    }
    final String groupId,title;
    final long sessionId;
    final List<Page> pages;
    NativeImageManifest(String group,String name,long session,List<Page> ordered){
        groupId=group;title=name;sessionId=session;pages=Collections.unmodifiableList(new ArrayList<>(ordered));
    }
    private static Object get(Object value,String method)throws Exception{
        Method m=value.getClass().getMethod(method);return m.invoke(value);
    }
    private static String str(Object v,String method)throws Exception{
        Object o=get(v,method);return o instanceof String?(String)o:"";
    }
    private static long num(Object v,String method)throws Exception{
        Object o=get(v,method);if(!(o instanceof Number))throw new IOException("OEM number missing");
        return ((Number)o).longValue();
    }
    private static boolean validId(String s){return !s.isEmpty()&&s.length()<=512&&s.indexOf('\u0000')<0;}
    private static String sha(File file,AutoDispatch.Guard guard)throws Exception{
        MessageDigest h=MessageDigest.getInstance("SHA-256");
        try(InputStream in=new FileInputStream(file)){
            byte[] buf=new byte[32768];int n;
            while((n=in.read(buf))!=-1){guard.check();h.update(buf,0,n);}
        }
        StringBuilder out=new StringBuilder();
        for(byte b:h.digest())out.append(String.format(Locale.ROOT,"%02x",b&255));
        return out.toString();
    }
    static NativeImageManifest read(Object group,List<?> ordered,Long expectedSession,AutoDispatch.Guard guard)throws Exception{
        if(group==null||!GROUP.equals(group.getClass().getName())||ordered==null||
            ordered.isEmpty()||ordered.size()>100)throw new IOException("Unexpected OEM image group");
        String groupId=str(group,"getGroupId");
        long sid=num(group,"getSessionId");
        boolean rec=expectedSession!=null;
        if(!validId(groupId)||rec&&(expectedSession<=0||sid!=expectedSession)||
            num(group,"getPicNums")!=ordered.size())throw new IOException("OEM image membership incomplete");
        File base=Environment.getExternalStorageDirectory().getCanonicalFile();
        Set<String> ids=new HashSet<>(),paths=new HashSet<>();List<Page> pages=new ArrayList<>();
        for(Object item:ordered){
            guard.check();
            if(item==null||!PIC.equals(item.getClass().getName())||
                !groupId.equals(str(item,"getGroupId")))throw new IOException("Image belongs to another document");
            String id=str(item,"getPicId"),path=str(item,"getPicPath");
            if(!validId(id)||!ids.add(id)||!path.startsWith("/"))throw new IOException("Ambiguous image identity");
            File file=new File(path).getCanonicalFile();
            String relative=OemImagePath.relative(base,file,rec);
            long n=file.length(),mtime=file.lastModified();
            if(!paths.add(relative)||!file.isFile()||n<=0||n>32L*1024*1024)
                throw new IOException("Missing or ambiguous original JPEG");
            String hash=sha(file,guard);
            if(!file.isFile()||file.length()!=n||file.lastModified()!=mtime)
                throw new IOException("Image changed while reading");
            // Preserve native markTime verbatim. Do not treat it as milliseconds
            // until OEM unit and zero/unknown semantics have been verified.
            long mark=rec?num(item,"getMarkTime"):-1;
            pages.add(new Page(id,relative,hash,n,mtime,mark,pages.size()));
        }
        guard.check();
        return new NativeImageManifest(groupId,str(group,"getTitle"),sid,pages);
    }
}
