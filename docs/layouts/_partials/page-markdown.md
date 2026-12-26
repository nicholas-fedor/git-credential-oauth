{{- /*
  The Markdown output of a page. The pages link to each other with paths such
  as /forges/. Hextra adds the version's path to those links in the HTML
  output, and this partial adds it in the Markdown output.
*/ -}}
{{- .Title | replaceRE "\n" " " | printf "# %s" }}
{{ replace .RawContent "](/" (printf "](%s" site.Home.RelPermalink) }}
