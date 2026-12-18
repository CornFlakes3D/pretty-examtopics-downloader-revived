**Two downloaders in one tool.** When you start it, you choose the source: **ExamTopics** or **ExamCademy**.
Both end up in the same study HTML with the built-in exam simulator.

### Download

| File | For |
|------|-----|
| `pretty-exam-downloader-windows-amd64.exe` | Windows (most PCs) |
| `pretty-exam-downloader-windows-arm64.exe` | Windows on ARM (e.g. Snapdragon laptops) |
| `pretty-exam-downloader-darwin-arm64` | macOS on Apple Silicon |
| `pretty-exam-downloader-darwin-amd64` | macOS on Intel |
| `pretty-exam-downloader-linux-amd64` | Linux |
| `SHA256SUMS.txt` | Checksums to verify the download |

On Windows just double-click the `.exe`. SmartScreen may warn because the file is not code-signed:
**More info**, then **Run anyway**. On macOS/Linux run `chmod +x` on the file first.

### New: ExamCademy

- Complete exam list of every provider, including exams the website hides behind "Show all".
- All questions of an exam with ExamCademy's explanation, every question type.
- From page 2 ExamCademy needs a free account: the tool explains how to copy your browser's login
  cookie, reads it from the clipboard and remembers it for your user.
- Polite and robust: pauses between pages, retries, catch-up pass, page cache to resume, partial
  results are always saved.

### Also

- Explanations now appear after Submit or Reveal, for ExamTopics viewer solutions too.
- Renamed from *pretty-examtopics-downloader-revived* to *Pretty Exam Downloader*.
- Daily live checks for both sites; their status is shown as badges in the README.

Full details: [README](https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived#readme).
