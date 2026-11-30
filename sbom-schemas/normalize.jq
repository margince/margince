def module_cache_url:
  if type == "string" then
    if startswith("file://$GOPATH/") then "file:///" + ltrimstr("file://") else . end
  else . end;

def regular_file($name; $hashes):
  (($name // "") | length) > 0 and any($hashes[]; . != $zero);

def cyclonedx:
  .components |= map(
    if .type == "file" then .name |= (ltrimstr($scan_root) | ltrimstr("/")) else . end
  )
  | (.components[].licenses[]?.license.url? | select(. != null)) |= module_cache_url;

def spdx22:
  INDEX(.files[] | select(regular_file(.fileName; [.checksums[]?.checksumValue]) | not); .SPDXID) as $removed
  | .files |= map(select(regular_file(.fileName; [.checksums[]?.checksumValue])))
  | if has("relationships") then
      .relationships |= map(select(($removed[.spdxElementId] | not) and ($removed[.relatedSpdxElement] | not)))
    else . end
  | (.hasExtractedLicensingInfos[]?.seeAlsos[]?) |= module_cache_url;

def spdx30:
  INDEX(."@graph"[] | select(.type == "software_File")
    | select(regular_file(.name; [.verifiedUsing[]?.hashValue]) | not); .spdxId) as $removed
  | ."@graph" |= map(
      if .type == "software_File" then
        select(regular_file(.name; [.verifiedUsing[]?.hashValue]))
      elif .type == "Relationship" then
        select($removed[.from] | not)
        | if (.to | length) > 0 then
            .to |= map(select($removed[.] | not))
            | select((.to | length) > 0)
          else . end
      elif .type == "software_Sbom" then
        .element |= map(select($removed[.] | not))
      else . end
    )
  | (."@graph"[].expandedlicensing_seeAlso[]?) |= module_cache_url;

if $format == "cdx" then cyclonedx
elif $format == "spdx221" then spdx22
elif $format == "spdx300" then spdx30
else error("unknown SBOM format: " + $format)
end
