package org.sogoupromise.asrpoc;

import android.content.Context;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.os.SystemClock;
import org.json.JSONObject;
import java.io.*;
import java.util.HashSet;
import java.util.Set;
import java.util.regex.*;

/** The live OEM process supplies a short recording/power permit throughout every network operation. */
final class CloudUpload {
    private static final Set<String> reportedNames=new HashSet<>();
    private static long nextNameReport=0;
    private static final Pattern DATE=Pattern.compile("/(\\d{4}\\.\\d{2})/(\\d{2}\\.\\d{2})/(\\d{8})_(\\d{6})_[^/]+\\.[wW][aA][vV]$");
    static boolean attempt(Context app,AutoDispatch.Guard guard)throws Exception{
        File dir=AutoDispatch.privateDir(app);
        if(!new File(dir,"sync-v192-enabled").isFile())return false;
        JSONObject state=AgentProbe.request(new JSONObject().put("op","sync_status")).getJSONObject("sync");
        String phase=state.optString("phase");
        if(!("armed".equals(phase)||"retry".equals(phase))||state.optInt("attempts")>=12)return false;
        JSONObject report=HistoryImport.readJson(new File(dir,"spool-v19-report.json"));
        if(report==null||!state.optString("record_id").equals(report.optString("record_id"))||!"staged".equals(report.optString("status")))return false;
        guard.check();
        HistoryImport.Entry entry=null;
        for(HistoryImport.Entry e:HistoryImport.catalogAuto(app))if(e.id.equals(report.optString("session_id")))entry=e;
        if(entry==null||entry.size!=report.optLong("source_size"))return false;
        JSONObject task=AutoDispatch.find(AgentProbe.request(new JSONObject().put("op","status")),entry);
        if(task==null||!"local_done".equals(task.optString("state")))return false;
        return attemptEntry(app,entry,state.getString("record_id"),guard,"org.sogoupromise.agent.upload.v192");
    }
    static boolean attemptAuto(Context app,AutoDispatch.Guard guard)throws Exception{
        if(!CloudSpool.enabled())return false;
        boolean pending=false;
        for(HistoryImport.Entry entry:CloudSpool.autoEntries(app)){
            guard.check();
            JSONObject state=CloudSpool.autoStatus(entry);
            String phase=state.optString("phase");
            if("uploading".equals(phase)){pending=true;continue;}
            if(!("armed".equals(phase)||"retry".equals(phase)))continue;
            pending=true;
            if(state.optLong("next_attempt")>System.currentTimeMillis()/1000L)continue;
            attemptEntry(app,entry,state.getString("record_id"),guard,"org.sogoupromise.agent.upload.v193");
            return true; // Reconcile again for the next record or pending retry.
        }
        // Only when the normal queue is idle. Reuse the guarded permit and
        // exact OEM catalog fingerprint, but never reopen a completed upload.
        if(!pending&&SystemClock.elapsedRealtime()>=nextNameReport){
            nextNameReport=SystemClock.elapsedRealtime()+30000L;
            for(HistoryImport.Entry entry:CloudSpool.autoEntries(app)){
                guard.check();String id=CloudSpool.recordId(entry);
                if(reportedNames.contains(id))continue;
                JSONObject state=CloudSpool.autoStatus(entry);
                if(!"done".equals(state.optString("phase"))||!id.equals(state.optString("record_id")))continue;
                boolean retry=attemptEntry(app,entry,id,guard,"org.sogoupromise.agent.upload.v193");
                if(!retry)reportedNames.add(id);
                break;
            }
        }
        return pending;
    }
    private static boolean attemptEntry(Context app,HistoryImport.Entry entry,String record,AutoDispatch.Guard guard,String socket)throws Exception{
        File source=new File(entry.path);
        Matcher m=DATE.matcher(entry.path);if(!m.find())return false;
        String d=m.group(3),t=m.group(4);
        String created=d.substring(0,4)+"-"+d.substring(4,6)+"-"+d.substring(6,8)+" "+t.substring(0,2)+":"+t.substring(2,4)+":"+t.substring(4,6);
        String name=entry.title.replaceAll("[\\p{Cntrl}]"," ").trim();
        if(name.isEmpty())name=source.getName();
        while(name.getBytes("UTF-8").length>256)name=name.substring(0,name.offsetByCodePoints(name.length(),-1));
        JSONObject start=new JSONObject().put("record_id",record).put("name",name).put("created",created).put("original_filename",source.getName());
        PowerPolicy.Lease power=new PowerPolicy.Lease(app);
        try(LocalSocket s=new LocalSocket()){
            guard.check();power.check();
            s.connect(new LocalSocketAddress(socket,LocalSocketAddress.Namespace.ABSTRACT));
            s.setSoTimeout(3000);
            if(s.getPeerCredentials().getUid()!=65534)throw new IOException("Unexpected upload peer");
            OutputStream out=s.getOutputStream();InputStream in=s.getInputStream();
            out.write((start.toString()+"\n").getBytes("UTF-8"));out.flush();
            long end=SystemClock.elapsedRealtime()+185000;
            while(SystemClock.elapsedRealtime()<end){
                guard.check();power.check();
                if(!source.isFile()||source.length()!=entry.size||source.lastModified()!=entry.mtime)throw new IOException("Original recording changed");
                out.write(1);out.flush();
                int result=in.read();
                if(result==1)return false;
                if(result==2||result<0)return true;
                if(result!=0)throw new IOException("Invalid upload permit reply");
                Thread.sleep(350);
            }
            return true;
        }finally{
            if(!power.release())throw new IOException("Upload wake lock release failed");
        }
    }
}
