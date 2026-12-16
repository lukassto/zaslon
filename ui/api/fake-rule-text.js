/**
 * German and Russian wording of the fake rules' descriptions. The real server serves the intent and the reason of every
 * built-in rule from `internal/messages/<language>.yml`, keyed by rule id; the fake carries the same idea for its few
 * sample rules, so a German or Russian preview shows rule texts in that language. English is the description of the rule.
 */

/** @typedef {'en' | 'de' | 'ru'} Lang */

/** @type {Readonly<Record<'de' | 'ru', Readonly<Record<string, string>>>>} */
const TEXTS = Object.freeze({
  de: Object.freeze({
    'git.push-force': 'Ein Force-Push kann gemeinsame Historie überschreiben.',
    'git.reset-hard': 'Verwirft Änderungen, die noch nicht committet sind.',
    'git.read': 'Git-Befehle, die nur lesen.',
    'fs.rm-recursive-root': 'Rekursives Löschen von Wurzel- oder Home-Verzeichnis.',
    'net.pipe-to-shell': 'Lädt Code herunter und führt ihn aus, ohne ihn zu lesen.',
    'secrets.dotenv-read': 'Liest eine Umgebungsdatei, die meist Secrets enthält.',
    'secrets.cloud-credentials': 'Cloud-Zugangsdateien darf ein Agent nie lesen.',
    'secrets.ssh-private-key': 'Private SSH-Schlüssel.',
    'k8s.read-secret': 'Liest Kubernetes-Secret-Objekte (Zugangsdaten des Clusters).',
    'k8s.delete': 'Löscht Objekte im Cluster.',
    'selfprotect.guard-files': 'Dateien des Guards, Host-Einstellungen und Hooks kann ein Agent nicht schreiben.',
    'pkg.install-global': 'Globale Installationen verändern den ganzen Rechner.',
    'pkg.install-lifecycle': 'Install-Skripte führen beliebigen Code aus.',
    'docker.privileged': 'Privilegierte Container brechen die Isolation auf.',
    'sudo.any': 'Jeder Befehl mit erhöhten Rechten.',
    'db.destructive-sql': 'Zerstörerisches SQL.',
    'lang.go-test': 'Go bauen und testen.',
    'lang.node-test': 'Node-Skripte für Test, Lint und Build.',
    'fs.read-only': 'Auflisten und Suchen.',
    'mcp.untrusted-tool': 'MCP-Tool ohne festgelegten Fingerabdruck.',
    'net.post-after-secret': 'Ausgehender POST. Blockiert, solange die Session einen Taint hat.',
  }),
  ru: Object.freeze({
    'git.push-force': 'Force-push может переписать общую историю.',
    'git.reset-hard': 'Отбрасывает незакоммиченные изменения.',
    'git.read': 'Команды git, которые только читают.',
    'fs.rm-recursive-root': 'Рекурсивное удаление корня или домашней папки.',
    'net.pipe-to-shell': 'Скачивает код и запускает его, не читая.',
    'secrets.dotenv-read': 'Читает файл окружения, где обычно лежат секреты.',
    'secrets.cloud-credentials': 'Файлы облачных учётных данных агент читать не может никогда.',
    'secrets.ssh-private-key': 'Приватные ключи SSH.',
    'k8s.read-secret': 'Читает объекты Secret в Kubernetes (учётные данные кластера).',
    'k8s.delete': 'Удаляет объекты кластера.',
    'selfprotect.guard-files': 'Файлы guard, настройки хоста и hook агент записывать не может.',
    'pkg.install-global': 'Глобальная установка меняет всю машину.',
    'pkg.install-lifecycle': 'Скрипты установки запускают произвольный код.',
    'docker.privileged': 'Привилегированные контейнеры нарушают изоляцию.',
    'sudo.any': 'Любая команда с повышенными правами.',
    'db.destructive-sql': 'Разрушительный SQL.',
    'lang.go-test': 'Сборка и тесты Go.',
    'lang.node-test': 'Скрипты Node для тестов, линтера и сборки.',
    'fs.read-only': 'Просмотр и поиск.',
    'mcp.untrusted-tool': 'Инструмент MCP без закреплённого отпечатка.',
    'net.post-after-secret': 'Исходящий POST. Блокируется, пока в сессии есть taint.',
  }),
});

/**
 * @param {{ id: string, desc: string, layer: string }} rule
 * @param {Lang} lang
 * @returns {string} The description in `lang`. A user or project rule, English and a rule without a translation keep their own text.
 */
export function descIn(rule, lang) {
  if (lang === 'en' || rule.layer !== 'embedded') return rule.desc;
  return TEXTS[lang][rule.id] ?? rule.desc;
}
