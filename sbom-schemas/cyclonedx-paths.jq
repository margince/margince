.components |= map(
  if .type == "file" then
    .name |= (ltrimstr($scan_root) | ltrimstr("/"))
  else . end
)
| (.components[].licenses[]?.license.url? | select(. != null)) |= (
  if startswith("file://$GOPATH/") then
    "file:///" + ltrimstr("file://")
  else . end
)
