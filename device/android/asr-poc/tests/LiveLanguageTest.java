package org.sogoupromise.asrpoc;
public final class LiveLanguageTest {
    public static void main(String[] args){
        for(String tag:new String[]{"zh","zh_CN","zh-cmn-Hans-CN","cmn","zh-Hans-CN"})
            if(!LiveLanguage.mandarin(LiveLanguage.normalize(tag)))throw new AssertionError(tag);
        for(String tag:new String[]{"zh-yue-Hant-HK","yue","zh-HK","zh-TW","en-US","","zh-anything"})
            if(LiveLanguage.mandarin(LiveLanguage.normalize(tag)))throw new AssertionError(tag);
        String old=LiveLanguage.normalize("zh-cmn-Hans-CN");
        String next=LiveLanguage.normalize("zh-yue-Hant-HK");
        String back=LiveLanguage.normalize("zh-cmn-Hans-CN");
        if(old.equals(next)||next.equals(back)||!old.equals(back))throw new AssertionError("route sequence");
        System.out.println("PASS: exact Mandarin aliases, unsupported language routes, switch sequence");
    }
}
