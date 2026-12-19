package org.sogoupromise.asrpoc;

import java.io.File;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** OEM media naming rules from the verified E2 audit. No grouping by date. */
final class OemImagePath {
    private static final Pattern REL=Pattern.compile(
        "(\\d{4})\\.(\\d{2})/(\\d{2})\\.(\\d{2})/(\\d{8})_(\\d{6})_(\\d{3})_(doc|rec)\\.jpg");
    static boolean validRelative(String relative,boolean recording){
        if(relative==null)return false;
        Matcher m=REL.matcher(relative);
        if(!m.matches()||!m.group(2).equals(m.group(3))||
            !m.group(5).equals(m.group(1)+m.group(2)+m.group(4))||
            !(recording?"rec":"doc").equals(m.group(8)))return false;
        try{
            java.time.LocalDate.parse(m.group(5),java.time.format.DateTimeFormatter.BASIC_ISO_DATE);
            java.time.LocalTime.of(Integer.parseInt(m.group(6).substring(0,2)),
                Integer.parseInt(m.group(6).substring(2,4)),Integer.parseInt(m.group(6).substring(4,6)));
            return true;
        }catch(RuntimeException e){return false;}
    }
    static String relative(File base,File file,boolean recording)throws Exception{
        String prefix=base.getCanonicalPath()+File.separator;
        String path=file.getCanonicalPath();
        if(!path.startsWith(prefix))throw new IllegalArgumentException("Image outside OEM media root");
        String rel=path.substring(prefix.length());
        if(!validRelative(rel,recording))throw new IllegalArgumentException("Invalid OEM image path");
        return rel;
    }
}
