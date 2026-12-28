# Browser-Dienst: Python und Chromium (Playwright). Bauen aus diesem Ordner: docker build -t stellwerk-browser browser
FROM python:3.12-slim-trixie
ENV PLAYWRIGHT_BROWSERS_PATH=/browser \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1
WORKDIR /app
COPY requirements.txt ./
# Die Playwright-Version bestimmt die Chromium-Version: für Sicherheitsupdates requirements.txt anheben.
# libatomic1 braucht das Node von Playwright, das schlanke Image hat es nicht.
RUN apt-get update && apt-get install -y --no-install-recommends libatomic1 \
 && pip install --no-cache-dir -r requirements.txt \
 && playwright install --with-deps --only-shell chromium \
 && rm -rf /var/lib/apt/lists/*
RUN useradd --system --uid 10002 --home-dir /nonexistent --shell /usr/sbin/nologin browser
COPY dienst.py druck.py formular.py netzfilter.py regeln.py felder.js ./

ENV HOME=/tmp
USER browser
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/health', timeout=4)"]
ENTRYPOINT ["python", "/app/dienst.py"]
