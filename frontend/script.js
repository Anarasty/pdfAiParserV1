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
        fileName.textContent = file.name;
        fileName.title = file.name;
        fileInfo.hidden = false;
        preview.src = pdfUrl;
        preview.hidden = false;
        previewEmpty.hidden = true;
        openPdf.href = pdfUrl;
        openPdf.hidden = false;
        previewCaption.textContent = `PDF · ${(file.size / 1024 / 1024).toLocaleString("ru-RU", {maximumFractionDigits: 2})} МБ`;
        setUploadStatus("PDF добавлен. Реквизиты можно заполнить вручную.");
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
    saveStatus.textContent = "";
});
form.addEventListener("change", () => {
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
        extraction_method: "manual",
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
