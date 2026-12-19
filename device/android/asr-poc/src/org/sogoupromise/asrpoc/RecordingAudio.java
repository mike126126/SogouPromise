package org.sogoupromise.asrpoc;
import java.io.File;
import java.io.IOException;
import java.util.Locale;

/** Exact OEM companion only. Never encode, modify, or search unrelated audio. */
final class RecordingAudio {
    static File preferred(File wav,long now)throws IOException{
        File source=wav.getCanonicalFile();
        String name=source.getName();
        if(!source.equals(wav)||!name.toLowerCase(Locale.ROOT).endsWith(".wav")||!source.isFile())return null;
        File mp3=new File(source.getParentFile(),name.substring(0,name.length()-4)+"_denoise.mp3");
        if(!mp3.equals(mp3.getCanonicalFile()))return null;
        if(mp3.exists()){
            if(!mp3.isFile()||mp3.length()<=0||now-mp3.lastModified()<6000)return null;
            return mp3;
        }
        // Genuine WAV-only fallback, not while OEM post-processing is pending.
        return now-source.lastModified()>=60000?source:null;
    }
}
