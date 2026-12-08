# Public TLS trust

`public_roots.pem` is the concatenation of Mozilla public CA certificates
in the development environment's `/usr/share/ca-certificates/mozilla/*.crt`
(bundle captured 2026-12-07). Mozilla NSS root store provenance:
https://wiki.mozilla.org/CA/Included_Certificates ; MPL-2.0 license included
in `public_roots.LICENSE`. No environment-specific proxy roots are included.
Refresh the bundle against a current reviewed Mozilla root set before a release;
do not copy the machine-wide trust store into the distribution. Normal
certificate chain, hostname and validity-time verification remains mandatory.
Private-IP preview connections continue using only the explicitly provisioned CA.
