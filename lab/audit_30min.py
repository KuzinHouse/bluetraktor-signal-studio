"""Audit a 30-minute OPC UA run from verify_cycle.ps1 -LogBase."""
import json
import re
import sys
from datetime import datetime
from pathlib import Path


def read(base, suffix):
    return Path(str(base) + suffix).read_text(encoding="utf-8-sig")


def fields(line):
    return dict(re.findall(r"(\w+)=(\S+)", line))


def evaluate(base):
    meta = json.loads(read(base, ".json"))
    before = json.loads(read(base, ".before.json"))
    log = read(base, ".log").splitlines()
    start, end = (datetime.fromisoformat(meta[k].replace("Z", "+00:00")) for k in ("start", "end"))
    elapsed = (end - start).total_seconds()
    commit, complete, total = [
        fields(next(line for line in log if line.startswith(prefix)))
        for prefix in ("commit ", "complete ", "frames=")
    ]
    stages = [s["Mode"] for s in before["Cycle"]]
    seen = set(re.findall(r"(\w+):true", " ".join(log)))
    lanes = [fields(line) for line in log if line.startswith("lane=")]
    rows = []
    errors = []
    if not (meta["frames"] == 180000 and meta["sessions"] == 4 and elapsed >= 1800
            and before["Running"] and before["Count"] == 2117 and before["Period"] == 10
            and "registered 2117 sessions 4" in log):
        errors.append("Конфигурация или длительность")
    if len(seen) != 9 or seen != set(stages) or any(s["Seconds"] != 1 for s in before["Cycle"]):
        errors.append("Цикл режимов")
    if meta["exitCode"] != 0:
        errors.append(f'Код завершения клиента {meta["exitCode"]}')
    for key, expected in dict(frames=180000, received=381060000, missing=0, duplicates=0,
                              serverLateValues=0, clientLateValues=0, skippedDelta=0, overrunDelta=0).items():
        if int(total[key]) != expected:
            errors.append(f'{key} = {total[key]}')
    if len(lanes) != 4:
        errors.append("Количество сеансов")
    for i, n in enumerate((529, 529, 529, 530)):
        lane = next(x for x in lanes if int(x["lane"]) == i)
        if lane["ready"] != f"{n}/{n}" or int(lane["samples"]) != n * 180000:
            errors.append(f"Сеанс {i+1}")
        rows.append(f'| {i+1} | {lane["ready"]} | {n*180000} | {lane["samples"]} |')
    metrics = []
    for name, data in (("Сервер", commit), ("Клиент", complete)):
        if int(data["lateFrames"]):
            errors.append(f'{name} — {data["lateFrames"]} тактов с опозданием')
        metrics.append("| " + name + " | " + " | ".join(data[k] for k in
            ("lateFrames", "p50", "p99", "p999", "max")) + " |")
    status = "Критерий выполнен" if not errors else "Критерий не выполнен"
    report = f"""# OPC UA · 30 минут при 10 мс

**{status}.** Принято {total['received']} из 381060000 значений. Пропуски — {total['missing']}, дубликаты — {total['duplicates']}.

Запуск клиента с {start.isoformat()} по {end.isoformat()} включал подключение и прогрев. Измерено {total['frames']} тактов. Локальный адрес `{before['Endpoint']}`, Secure = {before['Secure']}. Независимый клиент gopcua, четыре сеанса с подписками, без переподключений. Порог опоздания — 10 мс включительно с начала такта.

| Этап | Опоздавшие такты | p50 | p99 | p99,9 | Максимум |
|---|---:|---:|---:|---:|---:|
{chr(10).join(metrics)}

Сервер измерен по ServerTimestamp относительно SourceTimestamp. Для клиента взято время приёма последней декодированной части такта после восстановления порядка сообщений. Опоздавших значений на сервере — {total['serverLateValues']}, на клиенте — {total['clientLateValues']}. Прирост серверных счётчиков Skipped и Overruns — {total['skippedDelta']} и {total['overrunDelta']}.

| Сеанс | Переменные | Ожидалось | Получено |
|---|---:|---:|---:|
{chr(10).join(rows)}

Автосмена каждую секунду. Заданный цикл — {' → '.join(stages)}. При опросе состояния обнаружено {len(seen)} режимов. Время каждого перехода отдельно не измерялось.

Результат относится к этому запуску. [Журнал клиента]({base.name}.log) · [Метаданные]({base.name}.json) · [Начальное состояние]({base.name}.before.json)
"""
    if errors:
        report += "\n## Отклонения\n\n" + "".join(f"- {e}\n" for e in errors)
    return report, errors


if __name__ == "__main__":
    base = Path(sys.argv[1])
    report, errors = evaluate(base)
    base.with_name(base.name.upper() + ".md").write_text(report, encoding="utf-8")
    print(errors or "PASS")
    sys.exit(int(bool(errors)))

