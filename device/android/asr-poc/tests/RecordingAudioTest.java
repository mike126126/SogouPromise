package org.sogoupromise.asrpoc;
import java.io.*;
import java.nio.file.*;
public class RecordingAudioTest {
    static void check(boolean b){if(!b)throw new AssertionError();}
    public static void main(String[] args)throws Exception{
        File dir=Files.createTempDirectory("e2-audio").toFile().getCanonicalFile();
        long now=System.currentTimeMillis();
        File wav=new File(dir,"20261219120000_interview.wav"),mp3=new File(dir,"20261219120000_interview_denoise.mp3");
        Files.write(wav.toPath(),new byte[]{1});
        check(wav.setLastModified(now-1000));
        check(RecordingAudio.preferred(wav,now)==null);
        Files.write(mp3.toPath(),new byte[]{2});
        check(mp3.setLastModified(now-1000));
        check(RecordingAudio.preferred(wav,now)==null);
        check(mp3.setLastModified(now-10000));
        check(mp3.equals(RecordingAudio.preferred(wav,now)));
        check(mp3.delete());
        check(wav.setLastModified(now-61000));
        check(wav.equals(RecordingAudio.preferred(wav,now)));
        File other=new File(dir,"other.mp3");Files.write(other.toPath(),new byte[]{3});
        Files.createSymbolicLink(mp3.toPath(),other.toPath());
        check(RecordingAudio.preferred(wav,now)==null);
        System.out.println("PASS: OEM MP3 preference, unfinished file wait, WAV fallback and symlink rejection");
    }
}
