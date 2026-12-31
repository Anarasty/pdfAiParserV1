"use strict";

const navigation = document.querySelector(".navigation");
const sections = [...document.querySelectorAll(".document-section")];
const fileInput = document.querySelector("#pdf-upload");
const preview = document.querySelector("#pdf-preview");
const previewEmpty = document.querySelector("#preview-empty");
const openPdf = document.querySelector("#open-pdf");
const uploadStatus = document.querySelector("#upload-status");
const fileInfo = document.querySelector("#file-info");
const fileName = document.querySelector("#file-name");
const previewCaption = document.querySelector("#preview-caption");
const form = document.querySelector("#proforma-form");
const amount = document.querySelector("#amount");
const saveStatus = document.querySelector("#save-status");
const maxFileSize = 20 * 1024 * 1024;
let currentFile = null;
let pdfUrl = null;
let fileSelection = 0;
let recognitionController = null;
let recognitionVersion = 0;
let extractionMethod = "manual";
const recognizeButton = document.querySelector("#recognize-pdf");
const analysisStatus = document.querySelector("#analysis-status");
const analysisState = document.querySelector("#analysis-state");

function setRecognitionBusy(busy) {
    recognizeButton.disabled = busy || !currentFile;
    recognizeButton.textContent = busy ? "Распознаём…" : "Распознать с ИИ ↗";
    recognizeButton.title = currentFile ? "Отправить PDF в OpenRouter / DeepSeek" : "Добавьте PDF для распознавания";
    form.querySelectorAll("input, select, button").forEach(control => { control.disabled = busy; });
    document.querySelector(".analysis-card").setAttribute("aria-busy", String(busy));
}

function resetRecognition() {
    ++recognitionVersion;
    recognitionController?.abort();
    recognitionController = null;
    extractionMethod = "manual";
    analysisState.textContent = currentFile ? "Готов к анализу" : "Ожидает PDF";
    analysisStatus.textContent = "Добавьте PDF и нажмите «Распознать с ИИ». Поля заполнятся автоматически; результат нужно сверить с оригиналом.";
    setRecognitionBusy(false);
}

function fillRecognizedFields(invoice) {
    for (const name of ["proforma_country", "company_country", "document_number", "currency", "total_amount"]) {
        const control = form.elements.namedItem(name);
        const value = invoice[name] ?? "";
        if (control.tagName === "SELECT" && value && ![...control.options].some(option => option.value === value)) {
            let label = value;
            if (name.endsWith("country")) {
                try { label = new Intl.DisplayNames(["ru"], { type: "region" }).of(value) || value; } catch { /* Use ISO code. */ }
            }
            control.add(new Option(label, value));
        }
        control.value = value;
        control.setCustomValidity("");
    }
}

recognizeButton.addEventListener("click", async () => {
    if (!currentFile || recognitionController) return;
    if (window.location.protocol === "file:") {
        analysisStatus.textContent = "Для AI откройте страницу через Go-сервер: http://127.0.0.1:8080.";
        return;
    }
    const version = ++recognitionVersion;
    const controller = new AbortController();
    recognitionController = controller;
    const data = new FormData();
    data.append("file", currentFile);
    setRecognitionBusy(true);
    analysisState.textContent = "Обработка";
    analysisStatus.textContent = "Отправляем PDF в OpenRouter и ожидаем ответ DeepSeek. Это может занять до минуты.";
    saveStatus.textContent = "";
    try {
        const response = await fetch("/api/parse", { method: "POST", body: data, signal: controller.signal });
        let result;
        try { result = await response.json(); } catch { throw new Error("Сервер вернул неверный ответ. Проверьте, что запущен Go backend."); }
        if (!response.ok) throw new Error(result.error?.message || "Не удалось распознать PDF.");
        if (version !== recognitionVersion) return;
        if (!result.invoice || typeof result.invoice !== "object") throw new Error("В ответе сервера нет реквизитов.");
        fillRecognizedFields(result.invoice);
        extractionMethod = "ai";
        analysisState.textContent = "Проверьте поля";
        analysisStatus.textContent = ["Реквизиты подставлены. Сверьте их с PDF.", ...(result.warnings || [])].join(" ");
    } catch (error) {
        if (version !== recognitionVersion || error.name === "AbortError") return;
        analysisState.textContent = "Ошибка";
        analysisStatus.textContent = error instanceof TypeError ? "Не удалось связаться с backend. Проверьте запуск Go-сервера." : error.message;
    } finally {
        if (version === recognitionVersion) {
            recognitionController = null;
            setRecognitionBusy(false);
        }
    }
});

function showSection() {
    const requested = window.location.hash.slice(1);
    const sectionId = sections.some((section) => section.id === requested)
        ? requested
        : "proforma";
    sections.forEach((section) => {
        section.hidden = section.id !== sectionId;
    });
    navigation.querySelectorAll("a").forEach((link) => {
        if (link.hash === `#${sectionId}`)
            link.setAttribute("aria-current", "page");
        else link.removeAttribute("aria-current");
    });
}

window.addEventListener("hashchange", showSection);
showSection();

function releasePreview() {
    preview.removeAttribute("src");
    openPdf.removeAttribute("href");
    if (pdfUrl) URL.revokeObjectURL(pdfUrl);
    pdfUrl = null;
}

function setUploadStatus(message, error = false) {
    uploadStatus.textContent = message;
    uploadStatus.classList.toggle("error", error);
}

fileInput.addEventListener("change", async () => {
    const file = fileInput.files[0];
    const selection = ++fileSelection;
    fileInput.value = "";
    if (!file) return;
    saveStatus.textContent = "";
    if (file.size > maxFileSize) {
        setUploadStatus("Файл слишком большой. Выберите PDF до 20 МБ.", true);
        return;
    }
    try {
        const bytes = new Uint8Array(await file.slice(0, 5).arrayBuffer());
        if (selection !== fileSelection) return;
        const signature = String.fromCharCode(...bytes);
        if (signature !== "%PDF-") {
            setUploadStatus(
                "Не удалось определить PDF. Выберите файл в формате PDF.",
                true,
            );
            return;
        }
        const nextUrl = URL.createObjectURL(
            new Blob([file], {type: "application/pdf"}),
        );
        releasePreview();
        pdfUrl = nextUrl;
        currentFile = file;
        resetRecognition();
        form.reset();
        form.querySelectorAll("input").forEach(input => input.setCustomValidity(""));
        fileName.textContent = file.name;
        fileName.title = file.name;
        fileInfo.hidden = false;
        preview.src = pdfUrl;
        preview.hidden = false;
        previewEmpty.hidden = true;
        openPdf.href = pdfUrl;
        openPdf.hidden = false;
        previewCaption.textContent = `PDF · ${(file.size / 1024 / 1024).toLocaleString("ru-RU", {maximumFractionDigits: 2})} МБ`;
        setUploadStatus("PDF добавлен. Нажмите «Распознать с ИИ» или заполните поля вручную.");
    } catch {
        if (selection === fileSelection)
            setUploadStatus(
                "Не удалось прочитать файл. Попробуйте выбрать его снова.",
                true,
            );
    }
});

document.querySelector("#remove-file").addEventListener("click", () => {
    ++fileSelection;
    releasePreview();
    currentFile = null;
    resetRecognition();
    fileInfo.hidden = true;
    fileName.textContent = "";
    preview.hidden = true;
    previewEmpty.hidden = false;
    openPdf.hidden = true;
    previewCaption.textContent = "PDF · до 20 МБ";
    saveStatus.textContent = "";
    setUploadStatus("Нажмите «+», чтобы добавить PDF до 20 МБ.");
    fileInput.focus();
});

amount.addEventListener("input", () => amount.setCustomValidity(""));
form.addEventListener("input", () => {
    if (extractionMethod === "ai") extractionMethod = "ai_with_manual_edits";
    saveStatus.textContent = "";
});
form.addEventListener("change", () => {
    if (extractionMethod === "ai") extractionMethod = "ai_with_manual_edits";
    saveStatus.textContent = "";
});
form.addEventListener("submit", (event) => {
    event.preventDefault();
    const value = amount.value.trim();
    if (!/^\d+(?:[.,]\d{1,2})?$/.test(value)) {
        amount.setCustomValidity(
            "Введите неотрицательную сумму, например 638,00. Не более двух знаков после запятой.",
        );
        amount.reportValidity();
        return;
    }
    amount.setCustomValidity("");
    const numberInput = form.elements.namedItem("document_number");
    if (!numberInput.value.trim()) {
        numberInput.setCustomValidity("Введите номер проформы.");
        numberInput.reportValidity();
        numberInput.addEventListener(
            "input",
            () => numberInput.setCustomValidity(""),
            {once: true},
        );
        return;
    }
    if (!currentFile) {
        setUploadStatus("Добавьте PDF перед скачиванием реквизитов.", true);
        fileInput.focus();
        return;
    }
    const fields = Object.fromEntries(new FormData(form));
    fields.document_number = fields.document_number.trim();
    fields.total_amount = value.replace(",", ".");
    const document = {
        document_type: "proforma_invoice",
        ...fields,
        source_filename: currentFile.name,
        extraction_method: extractionMethod,
    };
    const jsonUrl = URL.createObjectURL(
        new Blob([JSON.stringify(document, null, 2)], {type: "application/json"}),
    );
    const link = window.document.createElement("a");
    link.href = jsonUrl;
    link.download = "proforma.json";
    window.document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(jsonUrl), 1000);
    saveStatus.textContent =
        "JSON подготовлен к скачиванию. PDF в него не включён.";
});

window.addEventListener("pagehide", (event) => {
    if (!event.persisted) releasePreview();
});
