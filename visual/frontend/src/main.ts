// Точка входа: связывает форму ввода, плеер и SSE-клиент.
// Слои:
//   форма → createStream(url, player, sink)
//   плеер → renderFrame(frame, explanation, array) на каждый notify.

import { attachPlaybackView, createPlayer, MAX_SPEED, MIN_SPEED } from "./player";
import { createStream } from "./stream";
import { renderFrame } from "./render";
import {
  buildBSTRunURL,
  buildDijkstraRunURL,
  buildGraphRunURL,
  buildHashTableRunURL,
  buildHeapRunURL,
  buildLevenshteinRunURL,
  buildLinkedListRunURL,
  buildListRunURL,
  buildQueueRunURL,
  buildRunURL,
  buildSortRunURL,
  buildStackRunURL,
  buildTreeTraversalRunURL,
  buildTrieRunURL,
  isSortAlgorithm,
  SORT_ALGORITHMS,
} from "./sse";
import { parseValues, parseTarget } from "./binarysearch";
import {
  parseBSTScenario,
  parseHashTableBucketCount,
  parseHashTableScenario,
  parseLinkedListScenario,
  parseListScenario,
  parseQueueCapacity,
  parseQueueScenario,
  parseSortValues,
  parseStackCapacity,
  parseStackScenario,
} from "./scenario";
import { parseTreeInput, parseTreeOrder } from "./tree";
import { checkTrieNodeLimit, parseTrieScenario } from "./trie";
import { parseGraphScenario } from "./graph";
import { parseHeapItems } from "./heap";
import { parseDijkstraScenario } from "./dijkstra";
import { parseLevenshteinScenario } from "./levenshtein";

const ALGORITHMS = [
  "binary-search",
  "stack",
  "queue",
  "list",
  "linked-list",
  "hash-table",
  "tree-traversal",
  "bst",
  "trie",
  "graph",
  "heap",
  "dijkstra",
  "levenshtein",
  // Маршруты сортировок — канонический список из sse.ts.
  ...SORT_ALGORITHMS,
] as const;
type Algorithm = (typeof ALGORITHMS)[number];

function getElement<T extends HTMLElement>(id: string): T {
  const el = document.getElementById(id);
  if (el === null) throw new Error(`id=${id} не найден в DOM`);
  return el as T;
}

function init(): void {
  const explanationEl = getElement<HTMLElement>("explanation");
  const arrayEl = getElement<HTMLElement>("array");
  const algorithmEl = getElement<HTMLSelectElement>("algorithm");
  const valuesEl = getElement<HTMLInputElement>("values");
  const targetEl = getElement<HTMLInputElement>("target");
  const capacityEl = getElement<HTMLInputElement>("capacity");
  const scriptEl = getElement<HTMLTextAreaElement>("script");
  const queueCapacityEl = getElement<HTMLInputElement>("queue-capacity");
  const queueScriptEl = getElement<HTMLTextAreaElement>("queue-script");
  const listScriptEl = getElement<HTMLTextAreaElement>("list-script");
  const linkedListScriptEl = getElement<HTMLTextAreaElement>("linked-list-script");
  const hashTableBucketsEl = getElement<HTMLInputElement>("hash-table-buckets");
  const hashTableScriptEl = getElement<HTMLTextAreaElement>("hash-table-script");
  const sortValuesEl = getElement<HTMLInputElement>("sort-values");
  const treeJsonEl = getElement<HTMLTextAreaElement>("tree-json");
  const treeOrderEl = getElement<HTMLSelectElement>("tree-order");
  const bstScriptEl = getElement<HTMLTextAreaElement>("bst-script");
  const trieScriptEl = getElement<HTMLTextAreaElement>("trie-script");
  const graphVerticesEl = getElement<HTMLInputElement>("graph-vertices");
  const graphEdgesEl = getElement<HTMLTextAreaElement>("graph-edges");
  const graphDirectedEl = getElement<HTMLSelectElement>("graph-directed");
  const graphModeEl = getElement<HTMLSelectElement>("graph-mode");
  const graphStartEl = getElement<HTMLInputElement>("graph-start");
  const graphStartFieldEl = getElement<HTMLElement>("graph-start-field");
  const graphTargetEl = getElement<HTMLInputElement>("graph-target");
  const graphTargetFieldEl = getElement<HTMLElement>("graph-target-field");
  const heapItemsEl = getElement<HTMLTextAreaElement>("heap-items");
  const dijkstraVerticesEl = getElement<HTMLInputElement>("dijkstra-vertices");
  const dijkstraEdgesEl = getElement<HTMLTextAreaElement>("dijkstra-edges");
  const dijkstraDirectedEl = getElement<HTMLSelectElement>("dijkstra-directed");
  const dijkstraStartEl = getElement<HTMLInputElement>("dijkstra-start");
  const dijkstraTargetEl = getElement<HTMLInputElement>("dijkstra-target");
  const levenshteinSourceEl = getElement<HTMLInputElement>("levenshtein-source");
  const levenshteinTargetEl = getElement<HTMLInputElement>("levenshtein-target");
  const binarySearchInputsEl = getElement<HTMLElement>("binary-search-inputs");
  const stackInputsEl = getElement<HTMLElement>("stack-inputs");
  const queueInputsEl = getElement<HTMLElement>("queue-inputs");
  const listInputsEl = getElement<HTMLElement>("list-inputs");
  const linkedListInputsEl = getElement<HTMLElement>("linked-list-inputs");
  const hashTableInputsEl = getElement<HTMLElement>("hash-table-inputs");
  const sortInputsEl = getElement<HTMLElement>("sort-inputs");
  const treeInputsEl = getElement<HTMLElement>("tree-inputs");
  const bstInputsEl = getElement<HTMLElement>("bst-inputs");
  const trieInputsEl = getElement<HTMLElement>("trie-inputs");
  const graphInputsEl = getElement<HTMLElement>("graph-inputs");
  const heapInputsEl = getElement<HTMLElement>("heap-inputs");
  const dijkstraInputsEl = getElement<HTMLElement>("dijkstra-inputs");
  const levenshteinInputsEl = getElement<HTMLElement>("levenshtein-inputs");
  const runEl = getElement<HTMLButtonElement>("run");
  const playerEl = getElement<HTMLElement>("player");
  const stepBackEl = getElement<HTMLButtonElement>("step-back");
  const stepForwardEl = getElement<HTMLButtonElement>("step-forward");
  const playPauseEl = getElement<HTMLButtonElement>("play-pause");
  const speedEl = getElement<HTMLInputElement>("speed");
  const speedLabelEl = getElement<HTMLElement>("speed-label");
  const seekEl = getElement<HTMLInputElement>("seek");
  const frameLabelEl = getElement<HTMLElement>("frame-label");

  // Старт существует только у dfs/bfs: в cycles сканирование начинается с
  // непосещённых корней, поле скрыто и его значение не уезжает в URL.
  // Цель существует только в bfs: поле показываем под режим, в dfs/cycles
  // оно скрыто и его значение не уезжает в URL.
  const syncGraphModeFields = (): void => {
    const mode = graphModeEl.value;
    graphStartFieldEl.hidden = mode === "cycles";
    graphTargetFieldEl.hidden = mode !== "bfs";
  };

  // Показываем поля ввода под выбранный алгоритм: у каждого свой блок.
  const syncInputs = (): void => {
    const algorithm = algorithmEl.value;
    binarySearchInputsEl.hidden = algorithm !== "binary-search";
    stackInputsEl.hidden = algorithm !== "stack";
    queueInputsEl.hidden = algorithm !== "queue";
    listInputsEl.hidden = algorithm !== "list";
    linkedListInputsEl.hidden = algorithm !== "linked-list";
    hashTableInputsEl.hidden = algorithm !== "hash-table";
    // Простые сортировки пользуются общим блоком ввода массива.
    sortInputsEl.hidden = !isSortAlgorithm(algorithm);
    treeInputsEl.hidden = algorithm !== "tree-traversal";
    bstInputsEl.hidden = algorithm !== "bst";
    trieInputsEl.hidden = algorithm !== "trie";
    graphInputsEl.hidden = algorithm !== "graph";
    heapInputsEl.hidden = algorithm !== "heap";
    dijkstraInputsEl.hidden = algorithm !== "dijkstra";
    levenshteinInputsEl.hidden = algorithm !== "levenshtein";
    syncGraphModeFields();
  };
  algorithmEl.addEventListener("change", syncInputs);
  graphModeEl.addEventListener("change", syncGraphModeFields);
  syncInputs();

  const player = createPlayer([]);
  let stream = createStream({ url: "/api/run", player });

  const updatePlayerControls = (): void => {
    const total = player.framesCount();
    const index = player.currentIndex();
    seekEl.min = "1";
    seekEl.max = String(Math.max(1, total));
    seekEl.value = String(index + 1);
    frameLabelEl.textContent = total === 0 ? "—" : `${index + 1} / ${total}`;
    playPauseEl.textContent = player.isPlaying() ? "⏸ Пауза" : "▶ Старт";
    stepBackEl.disabled = index === 0;
    stepForwardEl.disabled = total === 0 || index >= total - 1;
  };

  attachPlaybackView(player, {
    render: (frame) => renderFrame(frame, explanationEl, arrayEl),
    onRendered: () => {
      playerEl.hidden = false;
      updatePlayerControls();
    },
    onError: (message) => {
      // Повреждённый кадр (дрейф версий backend/frontend) не должен выходить
      // исключением из таймера плеера: плеер уже остановлен, показываем
      // понятную ошибку и обновляем контролы.
      explanationEl.textContent = message;
      updatePlayerControls();
    },
  });

  runEl.addEventListener("click", () => {
    try {
      const algorithm = algorithmEl.value as Algorithm;
      if (!ALGORITHMS.includes(algorithm)) {
        explanationEl.textContent = `алгоритм «${algorithm}» пока не подключён`;
        return;
      }
      // Вход проверяем до Run; URL собираем под алгоритм.
      let url: string;
      if (algorithm === "stack") {
        const capacity = parseStackCapacity(capacityEl.value);
        parseStackScenario(scriptEl.value, capacity); // валидация; на сервер уедет сырой текст
        url = buildStackRunURL(capacity, scriptEl.value);
      } else if (algorithm === "queue") {
        const capacity = parseQueueCapacity(queueCapacityEl.value);
        parseQueueScenario(queueScriptEl.value, capacity); // валидация; на сервер уедет сырой текст
        url = buildQueueRunURL(capacity, queueScriptEl.value);
      } else if (algorithm === "list") {
        parseListScenario(listScriptEl.value); // валидация; на сервер уедет сырой текст
        url = buildListRunURL(listScriptEl.value);
      } else if (algorithm === "linked-list") {
        parseLinkedListScenario(linkedListScriptEl.value); // валидация; на сервер уедет сырой текст
        url = buildLinkedListRunURL(linkedListScriptEl.value);
      } else if (algorithm === "hash-table") {
        const buckets = parseHashTableBucketCount(hashTableBucketsEl.value);
        parseHashTableScenario(hashTableScriptEl.value); // валидация; на сервер уедет сырой текст
        url = buildHashTableRunURL(buckets, hashTableScriptEl.value);
      } else if (algorithm === "tree-traversal") {
        parseTreeInput(treeJsonEl.value); // валидация; на сервер уедет сырой текст
        parseTreeOrder(treeOrderEl.value);
        url = buildTreeTraversalRunURL(treeJsonEl.value, treeOrderEl.value);
      } else if (algorithm === "bst") {
        parseBSTScenario(bstScriptEl.value); // валидация; на сервер уедет сырой текст
        url = buildBSTRunURL(bstScriptEl.value);
      } else if (algorithm === "trie") {
        // Вход проверяем до Run дважды: синтаксис и лимиты сценария, затем
        // dry-run пикового числа живых rune-узлов (та же семантика, что у
        // сервера до SSE). На сервер уедет сырой текст.
        const commands = parseTrieScenario(trieScriptEl.value);
        checkTrieNodeLimit(commands);
        url = buildTrieRunURL(trieScriptEl.value);
      } else if (algorithm === "graph") {
        // Вход проверяем до Run зеркально с сервером: поля, диапазоны и
        // лимиты; на сервер уходит разобранный и сериализованный сценарий.
        const scenario = parseGraphScenario({
          vertices: graphVerticesEl.value,
          edges: graphEdgesEl.value,
          directed: graphDirectedEl.value,
          mode: graphModeEl.value,
          start: graphModeEl.value === "cycles" ? "" : graphStartEl.value,
          target: graphModeEl.value === "bfs" ? graphTargetEl.value : "",
        });
        url = buildGraphRunURL(scenario);
      } else if (algorithm === "heap") {
        // Вход проверяем до Run зеркально с сервером; на сервер уходит
        // разобранный и сериализованный сценарий.
        const items = parseHeapItems(heapItemsEl.value);
        url = buildHeapRunURL(items);
      } else if (algorithm === "dijkstra") {
        // Вход проверяем до Run зеркально с сервером: поля, диапазоны и
        // лимиты; на сервер уходит разобранный и сериализованный сценарий.
        const scenario = parseDijkstraScenario({
          vertices: dijkstraVerticesEl.value,
          edges: dijkstraEdgesEl.value,
          directed: dijkstraDirectedEl.value,
          start: dijkstraStartEl.value,
          target: dijkstraTargetEl.value,
        });
        url = buildDijkstraRunURL(scenario);
      } else if (algorithm === "levenshtein") {
        // Вход проверяем до Run зеркально с сервером: UTF-16 surrogate и
        // лимит 20 rune; на сервер уходят сырые строки, пустая валидна.
        const scenario = parseLevenshteinScenario({
          source: levenshteinSourceEl.value,
          target: levenshteinTargetEl.value,
        });
        url = buildLevenshteinRunURL(scenario);
      } else if (isSortAlgorithm(algorithm)) {
        const values = parseSortValues(sortValuesEl.value);
        url = buildSortRunURL(algorithm, values);
      } else {
        const values = parseValues(valuesEl.value);
        const target = parseTarget(targetEl.value);
        url = buildRunURL(algorithm, values, target);
      }

      stream.stop();
      player.load([]); // новый Run — сбрасываем кадры, чтобы не смешивать с предыдущим
      playerEl.hidden = true;
      explanationEl.textContent = "Запрашиваю кадры у сервера…";
      arrayEl.replaceChildren();
      stream = createStream({
        url,
        player,
        sink: {
          onFrame: () => updatePlayerControls(),
          onError: (msg) => {
            explanationEl.textContent = `Ошибка: ${msg}`;
          },
          onEnd: () => updatePlayerControls(),
        },
      });
      void stream.start();
    } catch (err) {
      explanationEl.textContent = `Ошибка ввода: ${(err as Error).message}`;
    }
  });

  stepBackEl.addEventListener("click", () => player.stepBackward());
  stepForwardEl.addEventListener("click", () => player.stepForward());
  playPauseEl.addEventListener("click", () => {
    if (player.isPlaying()) player.pause();
    else player.play();
  });

  // Ползунок открывает весь публичный диапазон плеера (тикет 73):
  // в разметке заданы начальные min/max, а здесь синхронизируем их
  // с константами player.ts, чтобы пределы UI и плеера не разошлись.
  speedEl.min = String(MIN_SPEED);
  speedEl.max = String(MAX_SPEED);
  speedEl.addEventListener("input", () => {
    const value = Number(speedEl.value);
    player.setSpeed(value);
    speedLabelEl.textContent = `${value}×`;
  });
  // Начальное значение скорости синхронизируем с плеером.
  {
    const v = Number(speedEl.value);
    player.setSpeed(v);
    speedLabelEl.textContent = `${v}×`;
  }

  seekEl.addEventListener("input", () => {
    player.seek(Number(seekEl.value) - 1);
  });
}

init();