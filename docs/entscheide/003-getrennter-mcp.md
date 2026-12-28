# 003: Getrennter MCP-Server

Status: entschieden, Dezember 2026.

## Kontext

Ein Assistent (Claude) soll neue Stellen holen, genau bewerten, Dossier-Texte ablegen und den Stand nachführen. Das geschieht über das Model Context Protocol (MCP). Der Assistent läuft ausserhalb des Heimnetzes, Stellwerk selbst nicht.

## Entscheid

Der MCP-Server ist ein eigenes Repo ([stellwerk-mcp](https://github.com/Sorry4Nothing/stellwerk-mcp)) und ein eigener Dienst in C# / .NET. Er greift nur über die HTTP-API von Stellwerk zu (`openapi.yaml`), mit einem eigenen Token auf einem eigenen Port. Nie auf die Datenbank. Er bietet kein Löschen und keinen Versand.

## Gründe

- Der Zugang von aussen ist klein und einzeln abschaltbar: nur der Port des MCP-Servers geht nach aussen, Dashboard und Datenbank bleiben im Heimnetz.
- Die API ist der einzige Vertrag. Der MCP-Server kann nicht mehr, als die API erlaubt, und lässt sich mit erfundenen Daten testen.
- Das offizielle C#-SDK für MCP unterstützt Streamable HTTP und die Autorisierung, die gebraucht werden. Die Prüfung steht im Repo des MCP-Servers.
- C# / .NET ist in Stelleninseraten der Region verbreitet, das Repo dient auch als Referenz.

## Folgen

- Jede neue Fähigkeit des Assistenten braucht zuerst eine Route in der API von Stellwerk.
- Das Token (`STELLWERK_TOKEN`) und der Port (`STELLWERK_API_ADRESSE`) gehören zusammen. Ohne Token startet der Port nicht.
- Stellwerk verschickt Bewerbungen inzwischen selbst ([006](006-versand-nach-freigabe.md)). Für den MCP-Server ändert das nichts: Prüfen, Freigeben, Planen und Abbrechen antworten auf dem API-Port mit 403. Er kann nur lesen, wo eine Bewerbung steht.
- Stellwerk muss ohne den MCP-Server voll nutzbar bleiben.

Related: [005 Kein Login, zwei Ports](005-kein-login-zwei-ports.md), [README](../../README.md)
