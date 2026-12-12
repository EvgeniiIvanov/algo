// Тест публичного шва плеера (docs/SPEC.md, шов фронтенда): ошибка
// рендера кадра при воспроизведении не выходит из notify/таймера, а
// останавливает плеер и уходит в onError с понятным текстом. Без main.ts,
// index.html и global fetch — только публичные плеер, подписка и callbacks.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { attachPlaybackView, createPlayer } from "../src/player";
import type { Frame } from "../src/types";

const frame = (step: number): Frame => ({
  step,
  kind: "array",
  explanation: `шаг ${step}`,
  data: { values: [1, 3, 5], low: 0, high: 2, mid: -1, foundIndex: -1 },
});

/** Рендерер-шпион: бросает на заданном шаге, иначе сообщает об успехе. */
function renderSpy(failOnStep: number | null) {
  return vi.fn((f: Frame) => {
    if (f.step === failOnStep) {
      throw new Error("снимок массива: поле values должно быть массивом");
    }
    return true;
  });
}

describe("attachPlaybackView", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.clearAllTimers();
    vi.useRealTimers();
  });

  it("обычное воспроизведение: кадры доходят до UI без ошибок", () => {
    const player = createPlayer([frame(1), frame(2), frame(3)]);
    const onRendered = vi.fn();
    const onError = vi.fn();
    attachPlaybackView(player, { render: renderSpy(null), onRendered, onError });

    player.setSpeed(2); // 500 мс на кадр
    player.play();
    vi.advanceTimersByTime(2000);

    expect(onError).not.toHaveBeenCalled();
    expect(player.currentIndex()).toBe(2);
    expect(player.isPlaying()).toBe(false);
    expect(onRendered).toHaveBeenLastCalledWith(frame(3));
  });

  it("ошибка рендера на playback: pause, видимый текст ошибки и остановка", () => {
    const player = createPlayer([frame(1), frame(2)]);
    const pause = vi.spyOn(player, "pause");
    const onRendered = vi.fn();
    const onError = vi.fn();
    attachPlaybackView(player, { render: renderSpy(2), onRendered, onError });

    player.play();
    expect(player.isPlaying()).toBe(true);

    vi.advanceTimersByTime(1000); // скорость 1× — один шаг до повреждённого кадра

    expect(pause).toHaveBeenCalled();
    expect(player.isPlaying()).toBe(false);
    expect(player.currentIndex()).toBe(1);
    expect(onRendered).not.toHaveBeenCalled();
    // Один повреждённый кадр — ровно одна ошибка: после pause от подписчика
    // плеер не уведомляет UI повторно тем же кадром.
    expect(onError).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenLastCalledWith(
      "Ошибка отображения кадра: снимок массива: поле values должно быть массивом",
    );

    // Воспроизведение не продолжается само по себе после ошибки.
    vi.advanceTimersByTime(5000);
    expect(player.currentIndex()).toBe(1);
    expect(player.isPlaying()).toBe(false);
  });
});
