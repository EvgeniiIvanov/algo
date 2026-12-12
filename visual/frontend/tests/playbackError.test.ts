// Регрессия на P4 из docs/FINAL_REVIEW.md: ошибка рендеринга кадра при
// воспроизведении выходила из таймера плеера и оставляла UI без сообщения.
// Тест идёт через реальный UI-шов (main.ts): SSE → плеер → renderFrame →
// видимый текст ошибки и остановка воспроизведения. Разметка — настоящая
// index.html, потому что проверяется именно видимое пользователю поведение.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));

/** Смонтировать настоящую разметку index.html как DOM теста. */
function mountApp(): void {
  const html = readFileSync(join(here, "../index.html"), "utf8");
  const body = /<body>([\s\S]*)<\/body>/.exec(html);
  if (body === null) throw new Error("index.html без <body>");
  document.body.innerHTML = body[1];
}

/** Ответ с готовыми SSE-событиями: кадры отдаются одним чанком. */
function sseResponse(events: string[]): Response {
  const bytes = new TextEncoder().encode(events.join("\n\n") + "\n\n");
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(bytes);
      controller.close();
    },
  });
  return new Response(stream, {
    status: 200,
    headers: { "Content-Type": "text/event-stream; charset=utf-8" },
  });
}

/** Корректный кадр kind="array". */
const goodFrame = (step: number, explanation: string): string =>
  `data: ${JSON.stringify({
    step,
    kind: "array",
    explanation,
    data: { values: [1, 3, 5], low: 0, high: 2, mid: -1, foundIndex: -1 },
  })}`;

/** Повреждённый кадр: снимок массива, который renderFrame отвергает. */
const badFrame = (step: number, explanation: string): string =>
  `data: ${JSON.stringify({
    step,
    kind: "array",
    explanation,
    data: { values: "не массив", low: 0, high: 2, mid: -1, foundIndex: -1 },
  })}`;

/** Дать потоку и цепочке промисов отработать без реальных таймеров. */
async function flushAsync(): Promise<void> {
  for (let i = 0; i < 100; i++) {
    // Поток обновил счётчик кадров («N / M») — микрозадачи чтения отработали.
    if (/^\d+ \/ \d+$/.test(el<HTMLElement>("frame-label").textContent ?? "")) return;
    await Promise.resolve();
  }
  throw new Error("поток не разложил кадры в плеер");
}

/** Элемент разметки по id — иначе тест бессмыслен. */
function el<T extends HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (node === null) throw new Error(`id=${id} не найден в DOM`);
  return node as T;
}

/** Запустить Run, дождаться, пока поток разложит кадры в плеер. */
async function runWith(events: string[]): Promise<void> {
  vi.stubGlobal("fetch", (() => Promise.resolve(sseResponse(events))) as typeof fetch);
  el<HTMLButtonElement>("run").click();
  await flushAsync();
}

describe("воспроизведение кадров: ошибка рендера", () => {
  beforeEach(async () => {
    vi.useFakeTimers();
    vi.resetModules();
    mountApp();
    // main.ts регистрирует обработчики при импорте — импортируем после DOM.
    await import("../src/main");
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllTimers();
    vi.useRealTimers();
    document.body.innerHTML = "";
  });

  it("обычное воспроизведение корректных кадров продолжает работать", async () => {
    await runWith([
      goodFrame(1, "стартовый кадр"),
      goodFrame(2, "средний кадр"),
      goodFrame(3, "финальный кадр"),
    ]);
    expect(el<HTMLElement>("explanation").textContent).toBe("стартовый кадр");
    expect(el<HTMLElement>("frame-label").textContent).toBe("1 / 3");

    el<HTMLButtonElement>("play-pause").click();
    await vi.advanceTimersByTimeAsync(1000); // скорость по умолчанию 2× → 500 мс на кадр

    expect(el<HTMLElement>("explanation").textContent).toBe("финальный кадр");
    expect(el<HTMLElement>("frame-label").textContent).toBe("3 / 3");
    expect(el<HTMLButtonElement>("play-pause").textContent).toBe("▶ Старт");
  });

  it("ошибка рендера кадра на playback видна и останавливает плеер", async () => {
    await runWith([goodFrame(1, "стартовый кадр"), badFrame(2, "повреждённый кадр")]);
    // Кадры доехали до плеера: поток не оборвался на повреждённом снимке.
    expect(el<HTMLElement>("frame-label").textContent).toBe("1 / 2");

    el<HTMLButtonElement>("play-pause").click();
    await vi.advanceTimersByTimeAsync(500);

    // Плеер дошёл до повреждённого кадра, но исключение перехвачено UI:
    // видимая ошибка вместо немого зависания.
    expect(el<HTMLElement>("explanation").textContent).toContain("Ошибка отображения кадра");
    expect(el<HTMLElement>("explanation").textContent).toContain("values");
    expect(el<HTMLElement>("frame-label").textContent).toBe("2 / 2");
    // Воспроизведение остановлено, кнопка снова предлагает старт.
    expect(el<HTMLButtonElement>("play-pause").textContent).toBe("▶ Старт");

    // Таймер не продолжает воспроизведение после ошибки.
    await vi.advanceTimersByTimeAsync(2000);
    expect(el<HTMLButtonElement>("play-pause").textContent).toBe("▶ Старт");
  });
});
