package org.sogoupromise.asrpoc;

import android.content.Context;
import android.graphics.*;
import android.graphics.drawable.BitmapDrawable;
import android.os.Environment;
import android.text.Spannable;
import android.text.SpannableStringBuilder;
import android.text.style.ImageSpan;
import org.json.*;
import java.io.*;
import java.security.MessageDigest;
import java.util.*;
import java.util.regex.*;

/** Inline previews in the new summary panel only. Raw transcript still uses
 * the OEM paragraph adapter. Do not create a second recording text overlay. */
final class NativeSummaryImages {
    private static final Pattern CHAPTER=Pattern.compile("^##\\s+\\[音频 (\\d{2,3}):(\\d{2}):(\\d{2})\\]");
    static final class Thumb {
        final String key;
        final Bitmap bitmap;
        Thumb(String key,Bitmap bitmap){this.key=key;this.bitmap=bitmap;}
    }
    static Map<Integer,Thumb> load(JSONObject answer,HistoryImport.Entry entry,Map<Integer,Thumb> cache)throws Exception{
        Map<Integer,Thumb> out=new HashMap<>();
        if(answer==null||!CloudSpool.recordId(entry).equals(answer.optString("record_id")))return out;
        JSONArray pages=answer.optJSONArray("recording_image_pages");
        if(pages==null||pages.length()>100||pages.length()==0)return out;
        File base=Environment.getExternalStorageDirectory().getCanonicalFile();
        OemRecordingState recorder=new OemRecordingState();
        AutoDispatch.Guard guard=()->{if(!PowerPolicy.allowed()||!recorder.read().idle())throw new IOException("Recording priority");};
        // All decoded previews together stay near 2 MiB, independently of
        // source JPEG dimensions and document page count.
        int cap=Math.max(48,Math.min(192,(int)Math.sqrt(2L*1024*1024/(4L*pages.length()))));
        for(int i=0;i<pages.length();i++){
            guard.check();JSONObject p=pages.getJSONObject(i);
            String rel=p.optString("relative_path"),hash=p.optString("sha256");long size=p.optLong("size",0);
            if(p.optInt("ordinal",-1)!=i||!OemImagePath.validRelative(rel,true)||!hash.matches("[a-f0-9]{64}")||size<=0||size>32L*1024*1024)continue;
            File file=new File(base,rel).getCanonicalFile();
            if(!rel.equals(OemImagePath.relative(base,file,true))||!file.isFile()||file.length()!=size)continue;
            long modified=file.lastModified();String key=rel+"\n"+hash+"\n"+modified+"\n"+cap;
            Thumb old=cache.get(i);if(old!=null&&key.equals(old.key)){out.put(i,old);continue;}
            MessageDigest digest=MessageDigest.getInstance("SHA-256");
            try(InputStream in=new FileInputStream(file)){byte[] bytes=new byte[32768];int n;
                while((n=in.read(bytes))!=-1){guard.check();digest.update(bytes,0,n);}}
            StringBuilder hex=new StringBuilder();for(byte b:digest.digest())hex.append(String.format(Locale.ROOT,"%02x",b&255));
            if(!hash.contentEquals(hex)||file.length()!=size||file.lastModified()!=modified)continue;
            BitmapFactory.Options opts=new BitmapFactory.Options();opts.inJustDecodeBounds=true;
            BitmapFactory.decodeFile(file.getPath(),opts);
            if(opts.outWidth<=0||opts.outHeight<=0||(long)opts.outWidth*opts.outHeight>40_000_000L)continue;
            int sample=1;
            while(Math.max(opts.outWidth,opts.outHeight)/sample>cap)sample*=2;
            opts.inJustDecodeBounds=false;opts.inSampleSize=sample;opts.inPreferredConfig=Bitmap.Config.RGB_565;
            guard.check();Bitmap bitmap=BitmapFactory.decodeFile(file.getPath(),opts);guard.check();
            if(bitmap==null)continue;
            if(file.length()!=size||file.lastModified()!=modified){bitmap.recycle();continue;}
            out.put(i,new Thumb(key,bitmap));
        }
        return out;
    }
    private static Long seconds(JSONObject answer,int page,long duration){
        if(!"native_mark_filename_crosscheck".equals(answer.optString("recording_image_timing")))return null;
        JSONArray offsets=answer.optJSONArray("recording_image_offsets_ms");
        if(offsets==null||offsets.isNull(page))return null;
        long ms=offsets.optLong(page,-1);
        return ms>=0&&ms<=duration?ms:null;
    }
    private static String clock(long ms){
        long s=ms/1000;
        return String.format(Locale.ROOT,"%02d:%02d:%02d",s/3600,(s/60)%60,s%60);
    }
    private static void picture(SpannableStringBuilder b,Context c,int i,Long time,Map<Integer,Thumb> images){
        b.append("\n插图 "+(i+1)+(time==null?" · 时间待核实":" · 约 "+clock(time))+"\n");
        Thumb t=images.get(i);
        if(t!=null){
            BitmapDrawable drawable=new BitmapDrawable(c.getResources(),t.bitmap);
            int start=b.length();
            b.append("\uFFFC");
            drawable.setBounds(0,0,t.bitmap.getWidth(),t.bitmap.getHeight());
            b.setSpan(new ImageSpan(drawable,ImageSpan.ALIGN_BOTTOM),start,b.length(),Spannable.SPAN_EXCLUSIVE_EXCLUSIVE);
            b.append("\n");
        }else b.append("原图不在本机或尚未通过校验\n");
    }
    static CharSequence render(Context c,String text,JSONObject answer,long duration,Map<Integer,Thumb> thumbs){
        if(answer==null)return text;
        SpannableStringBuilder b=new SpannableStringBuilder();
        JSONObject f=answer.optJSONObject("recording_fusion");
        if(f!=null&&!f.optString("summary").isEmpty()){
            b.append("图文融合总结\n");
            if(f.optBoolean("stale"))b.append("逐字稿已有更新，此为历史结果。\n");
            if("recording_summary".equals(f.optString("source_mode")))b.append("依据录音概要、图片原文与视觉描述。\n");
            b.append(f.optString("summary")).append("\n\n原模板总结\n");
        }
        JSONArray pages=answer.optJSONArray("recording_image_pages");
        if(pages==null||pages.length()==0){b.append(text);return b;}
        String[] lines=text.split("\n",-1);
        ArrayList<Integer> headings=new ArrayList<>();ArrayList<Long> starts=new ArrayList<>();
        boolean chapters=false,valid=true;
        for(int i=0;i<lines.length;i++){
            String line=lines[i];
            if(line.startsWith("# ")){chapters=line.equals("# 章节概要");continue;}
            if(!chapters||!line.startsWith("## "))continue;
            Matcher m=CHAPTER.matcher(line);
            if(!m.find()){valid=false;break;}
            long h=Long.parseLong(m.group(1)),min=Long.parseLong(m.group(2)),sec=Long.parseLong(m.group(3));
            long ms=(h*3600+min*60+sec)*1000;
            if(min>=60||sec>=60||ms>duration||(!starts.isEmpty()&&ms<starts.get(starts.size()-1))){valid=false;break;}
            headings.add(i);starts.add(ms);
        }
        Map<Integer,List<Integer>> placement=new HashMap<>();Set<Integer> placed=new HashSet<>();
        if(valid&&!starts.isEmpty())for(int i=0;i<pages.length();i++){
            Long when=seconds(answer,i,duration);
            if(when==null||when<starts.get(0))continue;
            int at=0;while(at+1<starts.size()&&starts.get(at+1)<=when)at++;
            int end=headings.get(at)+1;while(end<lines.length&&!lines[end].startsWith("## ")&&!lines[end].startsWith("# "))end++;
            placement.computeIfAbsent(end-1,k->new ArrayList<>()).add(i);placed.add(i);
        }
        for(int i=0;i<lines.length;i++){
            b.append(lines[i]);if(i+1<lines.length)b.append("\n");
            List<Integer> photos=placement.get(i);if(photos!=null)for(int p:photos)picture(b,c,p,seconds(answer,p,duration),thumbs);
        }
        for(int i=0;i<pages.length();i++)if(!placed.contains(i))picture(b,c,i,seconds(answer,i,duration),thumbs);
        return b;
    }
}
