"""
integration_test.py — интеграционное тестирование системы построения маршрутов.

Запуск:
    1. Запустите сервер:  go run cmd/server/main.go
    2. Запустите скрипт: python integration_test.py

Результат:
    - таблица results_table.txt   — все 27 сценариев с метриками
    - карта   integration_map.html — маршруты на карте Вологды
"""

import requests
import json
import time
import math
import sys
from datetime import datetime

try:
    import folium
    HAS_FOLIUM = True
except ImportError:
    HAS_FOLIUM = False
    print("[!] folium не установлен, карта не будет построена. pip install folium")

# ─────────────────────────────────────────────
# 9 тестовых сценариев (start, end, label, категория)
# ─────────────────────────────────────────────
SCENARIOS = [
    # ── КОРОТКИЕ (< 1 км) ──────────────────────────────────────────────
    {
        "id": 1, "category": "short", "label": "С1: Исторический центр",
        "start": {"lat": 59.2204, "lon": 39.8910},
        "end":   {"lat": 59.2245, "lon": 39.8840},
    },
    {
        "id": 2, "category": "short", "label": "С2: Жилой квартал у реки",
        "start": {"lat": 59.2160, "lon": 39.8780},
        "end":   {"lat": 59.2195, "lon": 39.8850},
    },
    {
        "id": 3, "category": "short", "label": "С3: Район набережной",
        "start": {"lat": 59.2235, "lon": 39.8960},
        "end":   {"lat": 59.2270, "lon": 39.9015},
    },
    # ── СРЕДНИЕ (1–3 км) ───────────────────────────────────────────────
    {
        "id": 4, "category": "medium", "label": "С4: Вокзал → центр",
        "start": {"lat": 59.2190, "lon": 39.8742},
        "end":   {"lat": 59.2239, "lon": 39.8930},
    },
    {
        "id": 5, "category": "medium", "label": "С5: Кремль → парк Мира",
        "start": {"lat": 59.2239, "lon": 39.8845},
        "end":   {"lat": 59.2345, "lon": 39.9050},
    },
    {
        "id": 6, "category": "medium", "label": "С6: Набережная через центр",
        "start": {"lat": 59.2180, "lon": 39.8870},
        "end":   {"lat": 59.2300, "lon": 39.9000},
    },
    # ── ДЛИННЫЕ (> 3 км) ───────────────────────────────────────────────
    {
        "id": 7, "category": "long", "label": "С7: Вокзал → парк Мира",
        "start": {"lat": 59.2190, "lon": 39.8742},
        "end":   {"lat": 59.2345, "lon": 39.9050},
    },
    {
        "id": 8, "category": "long", "label": "С8: Запад → восток центра",
        "start": {"lat": 59.2200, "lon": 39.8680},
        "end":   {"lat": 59.2280, "lon": 39.9120},
    },
    {
        "id": 9, "category": "long", "label": "С9: Север → юг",
        "start": {"lat": 59.2310, "lon": 39.8820},
        "end":   {"lat": 59.2155, "lon": 39.9010},
    },
]

# 3 конфигурации ползунков
CONFIGS = [
    {"name": "историческое", "sliders": [9, 1, 1, 1]},
    {"name": "зелёное",       "sliders": [1, 3, 9, 1]},
    {"name": "сбалансир.",    "sliders": [5, 5, 5, 5]},
]

BASE_URL = "http://localhost:8080"
CATEGORY_COLORS = {"short": "red", "medium": "blue", "long": "green"}

# ─────────────────────────────────────────────
# Вспомогательные функции
# ─────────────────────────────────────────────

def build_matrix(sliders):
    """Строит матрицу попарных сравнений из ползунков."""
    n = len(sliders)
    return [[sliders[i] / sliders[j] for j in range(n)] for i in range(n)]


def check_server():
    try:
        r = requests.get(f"{BASE_URL}/api/health", timeout=3)
        return r.status_code == 200
    except Exception:
        return False


def get_shortest(scenario):
    payload = {
        "start": scenario["start"],
        "end":   scenario["end"],
    }
    r = requests.post(f"{BASE_URL}/api/route/shortest", json=payload, timeout=120)
    r.raise_for_status()
    data = r.json()
    features = data.get("features", [])
    if not features:
        return None
    props = features[0].get("properties", {})
    coords = features[0]["geometry"]["coordinates"]
    return {
        "distance": props.get("distance", 0),
        "duration": props.get("duration", 0),
        "coords":   coords,
    }


def get_interesting(scenario, sliders):
    matrix = build_matrix(sliders)
    payload = {
        "start":             scenario["start"],
        "end":               scenario["end"],
        "comparison_matrix": matrix,
        "max_distance":      0,
    }
    r = requests.post(f"{BASE_URL}/api/route/interesting", json=payload, timeout=120)
    r.raise_for_status()
    data = r.json()
    features = data.get("features", [])
    weights  = data.get("weights", [])
    cr       = data.get("consistency_ratio", 0.0)
    routes = []
    for f in features:
        props  = f.get("properties", {})
        coords = f["geometry"]["coordinates"]
        routes.append({
            "rank":      props.get("rank", 0),
            "ahp_score": props.get("ahp_score", 0),
            "distance":  props.get("distance", 0),
            "duration":  props.get("duration", 0),
            "scores":    props.get("scores", {}),
            "coords":    coords,
        })
    return routes, weights, cr


def validate_route(route, budget=None):
    """Возвращает список найденных нарушений."""
    issues = []
    if not route.get("coords"):
        issues.append("нет координат")
    if budget and route["distance"] > budget * 1.02:   # допуск 2%
        issues.append(f"длина {route['distance']} > бюджет {budget:.0f}")
    return issues


# ─────────────────────────────────────────────
# Основная логика
# ─────────────────────────────────────────────

def main():
    print("=" * 70)
    print(f"  Интеграционный тест  |  {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
    print("=" * 70)

    if not check_server():
        print("\n[ОШИБКА] Сервер недоступен. Запустите: go run cmd/server/main.go")
        sys.exit(1)
    print("[OK] Сервер доступен\n")

    results = []   # список строк таблицы
    map_routes = []  # для карты

    total = len(SCENARIOS) * len(CONFIGS)
    done  = 0

    for sc in SCENARIOS:
        print(f"── {sc['label']} ──")

        # Кратчайший маршрут
        try:
            sh = get_shortest(sc)
            d_sh = sh["distance"] if sh else 0
            print(f"   Кратчайший: {d_sh:.0f} м")
            if sh:
                map_routes.append({
                    "coords":   sh["coords"],
                    "color":    CATEGORY_COLORS[sc["category"]],
                    "label":    f"{sc['label']} — кратчайший ({d_sh:.0f} м)",
                    "dash":     [5, 5],
                    "weight":   2,
                })
        except Exception as e:
            print(f"   [!] Ошибка кратчайшего: {e}")
            d_sh = 0

        for cfg in CONFIGS:
            done += 1
            tag = f"[{done}/{total}]"
            try:
                t0 = time.time()
                routes, weights, cr = get_interesting(sc, cfg["sliders"])
                elapsed = (time.time() - t0) * 1000

                best = next((r for r in routes if r["rank"] == 1), routes[0] if routes else None)
                if not best:
                    raise ValueError("нет маршрутов в ответе")

                budget_b1 = d_sh * 2.0
                issues = validate_route(best, budget_b1)
                weight_sum = round(sum(weights), 3) if weights else None
                if weight_sum is not None and abs(weight_sum - 1.0) > 0.001:
                    issues.append(f"сумма весов = {weight_sum}")

                status = "OK" if not issues else "WARN: " + "; ".join(issues)
                overshoot = (best["distance"] / d_sh * 100) if d_sh else 0

                row = {
                    "id":         sc["id"],
                    "сценарий":   sc["label"],
                    "категория":  sc["category"],
                    "профиль":    cfg["name"],
                    "d_sh, м":    f"{d_sh:.0f}",
                    "d_best, м":  f"{best['distance']:.0f}",
                    "% от кратч": f"{overshoot:.0f}%",
                    "ahp_score":  f"{best['ahp_score']:.3f}",
                    "CR":         f"{cr:.3f}",
                    "∑w":         f"{weight_sum:.3f}" if weight_sum else "—",
                    "время, мс":  f"{elapsed:.0f}",
                    "статус":     status,
                }
                results.append(row)
                print(f"   {tag} {cfg['name']:14s}  d={best['distance']:.0f} м  "
                      f"({overshoot:.0f}% от кратч.)  ahp={best['ahp_score']:.3f}  "
                      f"{elapsed:.0f} мс  [{status}]")

                # Добавляем лучший маршрут на карту
                map_routes.append({
                    "coords":  best["coords"],
                    "color":   CATEGORY_COLORS[sc["category"]],
                    "label":   f"{sc['label']} / {cfg['name']} — rank1 ({best['distance']:.0f} м, ahp={best['ahp_score']:.3f})",
                    "dash":    None,
                    "weight":  3,
                })

            except Exception as e:
                print(f"   {tag} {cfg['name']:14s}  [ОШИБКА] {e}")
                results.append({
                    "id": sc["id"], "сценарий": sc["label"], "категория": sc["category"],
                    "профиль": cfg["name"], "статус": f"ОШИБКА: {e}",
                })
        print()

    # ── Таблица результатов ──────────────────────────────────────────────
    print("\n" + "=" * 70)
    print("  СВОДНАЯ ТАБЛИЦА РЕЗУЛЬТАТОВ")
    print("=" * 70)

    cols = ["id", "категория", "профиль", "d_sh, м", "d_best, м",
            "% от кратч", "ahp_score", "CR", "∑w", "время, мс", "статус"]

    col_w = {c: max(len(c), max((len(str(r.get(c, ""))) for r in results), default=0))
             for c in cols}

    header = "  ".join(c.ljust(col_w[c]) for c in cols)
    sep    = "  ".join("-" * col_w[c] for c in cols)
    print(header)
    print(sep)
    for r in results:
        print("  ".join(str(r.get(c, "")).ljust(col_w[c]) for c in cols))

    # ── Сохранить таблицу ──────────────────────────────────────────────
    with open("results_table.txt", "w", encoding="utf-8") as f:
        f.write(f"Интеграционный тест  {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}\n\n")
        f.write(header + "\n" + sep + "\n")
        for r in results:
            f.write("  ".join(str(r.get(c, "")).ljust(col_w[c]) for c in cols) + "\n")
    print(f"\n[OK] Таблица сохранена: results_table.txt")

    ok_count   = sum(1 for r in results if "OK" in r.get("статус", ""))
    warn_count = sum(1 for r in results if "WARN" in r.get("статус", ""))
    err_count  = sum(1 for r in results if "ОШИБКА" in r.get("статус", ""))
    print(f"     Итого: {ok_count} OK  |  {warn_count} WARN  |  {err_count} ОШИБКА  из {len(results)}")

    # ── Карта ──────────────────────────────────────────────────────────
    if not HAS_FOLIUM:
        return

    m = folium.Map(location=[59.225, 39.895], zoom_start=14, tiles="CartoDB positron")

    # Легенда
    legend_html = """
    <div style="position:fixed;bottom:30px;left:30px;z-index:9999;
                background:#fff;padding:10px 14px;border:1px solid #aaa;
                border-radius:6px;font-family:serif;font-size:13px">
      <b>Категории маршрутов</b><br>
      <span style="color:red">&#9644;</span> Короткие (&lt;1 км)<br>
      <span style="color:blue">&#9644;</span> Средние (1–3 км)<br>
      <span style="color:green">&#9644;</span> Длинные (&gt;3 км)<br>
      <hr style="margin:4px 0">
      ── пунктир: кратчайший<br>
      ── сплошная: интересный
    </div>"""
    m.get_root().html.add_child(folium.Element(legend_html))

    for mr in map_routes:
        coords_latlon = [[c[1], c[0]] for c in mr["coords"]]
        if not coords_latlon:
            continue
        dash_array = "5 5" if mr.get("dash") else None
        folium.PolyLine(
            coords_latlon,
            color=mr["color"],
            weight=mr["weight"],
            opacity=0.8,
            dash_array=dash_array,
            tooltip=mr["label"],
        ).add_to(m)

    # Маркеры стартов и финишей
    colors_fg = {"short": "red", "medium": "blue", "long": "green"}
    for i, sc in enumerate(SCENARIOS):
        color = colors_fg[sc["category"]]
        folium.CircleMarker(
            [sc["start"]["lat"], sc["start"]["lon"]],
            radius=6, color=color, fill=True, fill_color=color, fill_opacity=1,
            tooltip=f"{sc['label']} — старт",
        ).add_to(m)
        folium.CircleMarker(
            [sc["end"]["lat"], sc["end"]["lon"]],
            radius=6, color=color, fill=True, fill_color="white", fill_opacity=1,
            weight=2.5,
            tooltip=f"{sc['label']} — финиш",
        ).add_to(m)
        # Подпись
        folium.Marker(
            [sc["start"]["lat"], sc["start"]["lon"]],
            icon=folium.DivIcon(
                html=f'<div style="font-size:11px;font-weight:bold;color:{color}">С{sc["id"]}</div>',
                icon_size=(20, 16), icon_anchor=(0, 8),
            ),
        ).add_to(m)

    map_path = "integration_map.html"
    m.save(map_path)
    print(f"[OK] Карта сохранена: integration_map.html")


if __name__ == "__main__":
    main()
