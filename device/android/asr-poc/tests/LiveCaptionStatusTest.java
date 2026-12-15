package org.sogoupromise.asrpoc;
public final class LiveCaptionStatusTest {
    static void eq(String expected,String got){if(!java.util.Objects.equals(expected,got))throw new AssertionError("expected "+expected+" got "+got);}
    public static void main(String[] args){
        eq("本地中文转写准备就绪",LiveCaptionStatus.label(2,false,false,false,false,true,false,false));
        eq("正在启动本地转写…",LiveCaptionStatus.label(1,true,false,false,false,true,false,false));
        eq("正在聆听…",LiveCaptionStatus.label(1,true,false,false,false,true,true,false));
        eq(null,LiveCaptionStatus.label(1,true,false,true,false,true,true,false));
        eq("已暂停",LiveCaptionStatus.label(3,true,false,false,false,true,false,false));
        eq(null,LiveCaptionStatus.label(3,false,false,false,false,true,false,false));
        eq("本地转写暂不可用",LiveCaptionStatus.label(1,true,false,false,true,true,true,false));
        eq("本地转写暂不可用",LiveCaptionStatus.label(1,true,false,false,false,false,true,false));
        eq("本地转写暂不可用",LiveCaptionStatus.label(1,true,false,false,false,true,true,true));
        eq(null,LiveCaptionStatus.label(1,true,true,false,true,true,true,false));
        eq(null,LiveCaptionStatus.label(1,false,false,false,false,true,false,false));
        eq(null,LiveCaptionStatus.label(99,true,false,false,false,true,false,false));
        System.out.println("PASS: live caption status policy (12 cases)");
    }
}
