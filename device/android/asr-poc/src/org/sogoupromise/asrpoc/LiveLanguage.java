package org.sogoupromise.asrpoc;
import java.util.Locale;
/** Never classify Cantonese as Mandarin just because the tag starts with zh. */
final class LiveLanguage {
    static String normalize(Object value){
        if(value==null)return "";
        String s=String.valueOf(value).trim().toLowerCase(Locale.ROOT).replace('_','-');
        if(s.equals("zh")||s.equals("zh-cn")||s.equals("zh-hans")||s.equals("zh-hans-cn")
            ||s.equals("zh-cmn-hans-cn")||s.equals("zh-cmn")||s.equals("cmn")||s.equals("cmn-hans-cn")||s.equals("cmn-cn"))return "mandarin";
        // Tags are only used for generation comparison, never model paths.
        return s;
    }
    static boolean mandarin(String route){return "mandarin".equals(route);}
    private LiveLanguage(){}
}
