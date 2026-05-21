# #005 — Expand app-origin detection coverage

| | |
|---|---|
| **Category** | Detection & categorization |
| **Priority** | High |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

`lib/detect.sh` covers JetBrains IDEs, Android Studio, Eclipse heapdumps, JVM crash dumps, Gradle/Maven, Jenkins, JetBrains app-support paths, basic Tomcat/Cassandra/Kafka/ES path heuristics. Many heavy JVM-based products in real environments aren't covered: Atlassian suite (Confluence, Jira, Bitbucket), Hadoop family, Spark, Flink, Logstash, Spring Boot apps, Solr, NetBeans, DBeaver, Burp Suite, Ghidra, etc.

Adding more patterns is pure additive change with high user value — users immediately see meaningful app names in the table instead of "Unknown".

ROADMAP entry: *"Solr, Cassandra, Kafka, Hadoop, Spark, Flink, Logstash, Spring Boot apps, Confluence/Jira/Bitbucket (all Atlassian), Tomcat catalina.out cross-reference."*

## Goals

- Detection covers all major JVM-based products encountered on engineer/admin machines and servers
- Adding a new rule is a 2-line change
- New detection rules ship with bats coverage

## Acceptance criteria

- [ ] New filename patterns added in `_hsweep_detect_by_filename`:
  - NetBeans, DBeaver, DataGrip variants, Ghidra, Burp Suite, ZAP, Minecraft Java Edition
- [ ] New path heuristics added in `_hsweep_detect_by_path`:
  - `*/confluence/*` → Confluence
  - `*/jira/*`, `*/atlassian-jira/*` → Jira
  - `*/bitbucket/*` → Bitbucket
  - `*/solr/*` → Solr
  - `*/hadoop/*` → Hadoop
  - `*/spark/*` → Spark
  - `*/flink/*` → Flink
  - `*/logstash/*` → Logstash
  - `*/spring-boot/*`, `*/.spring/*` → Spring Boot
  - `*/.local/share/Steam/*Minecraft*` → Minecraft
- [ ] `tests/detect.bats` extended with one test per new rule (at least 10 new tests)
- [ ] README "Supported apps" section enumerates the full list

## Implementation notes

Pure additive in `lib/detect.sh`:

```bash
_hsweep_detect_by_filename() {
  ...
  java_error_in_netbeans*)   echo "NetBeans" ;;
  java_error_in_dbeaver*)    echo "DBeaver" ;;
  java_error_in_ghidra*)     echo "Ghidra" ;;
  ...
}

_hsweep_detect_by_path() {
  ...
  */confluence/*) echo "Confluence" ;;
  */jira/*|*/atlassian-jira/*) echo "Jira" ;;
  ...
}
```

Order matters: more specific patterns first. Test conflicts: if a file is in `~/.gradle/` AND named `java_error_in_intellij.hprof`, filename should win (current code already does this).

Consider extracting rules into `share/detection-rules.json` if `#001 Windows support` lands first — avoids duplication. If not, keep inline.

Files to touch:

- `lib/detect.sh` — add filename + path branches
- `tests/detect.bats` — one `@test` per new app
- `README.md` — add "Supported apps" list

## Out of scope

- Content-based detection (parse dump for JVM properties — covered by `#006`)
- App version detection (we only identify the product, not version)

## References

- ROADMAP.md section: `Detection & categorization`
- Related: `#001` (Windows ports may want shared JSON), `#004` (content validation provides another signal), `#006` (JVM version)
