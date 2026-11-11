"""Verify and render the fictional PDF produced by TestReportFullWorkflow (requires Poppler)."""
import argparse
from pathlib import Path
import subprocess
import xml.etree.ElementTree as ET

parser = argparse.ArgumentParser()
parser.add_argument("pdf", type=Path)
parser.add_argument("output", type=Path)
args = parser.parse_args()
args.output.mkdir(parents=True, exist_ok=True)

def run(*command):
    return subprocess.run(command, check=True, capture_output=True, text=True).stdout

text = run("pdftotext", "-layout", str(args.pdf), "-")
for marker in ("BUKTI_DIPILIH_M5", "HASIL_RETEST_FAILED", "HASIL_RETEST_PASSED", "Ditutup: 1", "HIGH: 1"):
    assert marker in text, f"Missing selected content: {marker}"
for marker in ("JANGAN_EKSPOR_M5", "TEMUAN_TIDAK_DIPILIH", "synthetic-secret"):
    assert marker not in text, f"Unexpected unselected/private content: {marker}"
images = run("pdfimages", "-list", str(args.pdf))
image_rows = [line for line in images.splitlines() if line.strip() and line.split()[0].isdigit()]
assert len(image_rows) == 1, f"Expected exactly one selected screenshot: {images}"
xml = run("pdftotext", "-bbox", str(args.pdf), "-")
root = ET.fromstring(xml)
ns = {"x": "http://www.w3.org/1999/xhtml"}
pages = root.findall(".//x:page", ns)
assert 3 <= len(pages) <= 10, "Unexpected demo pagination"
for number, page in enumerate(pages, start=1):
    words = page.findall(".//x:word", ns)
    assert words, f"Empty page {number}"
    page_text = " ".join(word.text or "" for word in words)
    assert "FINDINGTRAIL" in page_text and "RAHASIA" in page_text, f"Missing header/footer on page {number}"
    for word in words:
        assert float(word.attrib["xMin"]) >= 40 and float(word.attrib["xMax"]) <= 556, f"Horizontal overflow: {word.text}"
        assert float(word.attrib["yMin"]) >= 20 and float(word.attrib["yMax"]) <= 822, f"Vertical overflow: {word.text}"
(args.output / "report.txt").write_text(text, encoding="utf-8")
run("pdftoppm", "-scale-to", "1250", "-png", str(args.pdf), str(args.output / "page"))
print(f"PASS: {len(pages)} A4 pages, selected text and screenshot, both retests, no omitted data or text overflow")
