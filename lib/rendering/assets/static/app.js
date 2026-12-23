const navToggle = document.querySelector(".nav-toggle");
const primaryNav = document.querySelector(".site-nav");

if (navToggle && primaryNav) {
  navToggle.addEventListener("click", () => {
    const open = primaryNav.classList.toggle("open");
    navToggle.setAttribute("aria-expanded", String(open));
  });
  primaryNav.addEventListener("click", (event) => {
    if (event.target instanceof HTMLAnchorElement) {
      primaryNav.classList.remove("open");
      navToggle.setAttribute("aria-expanded", "false");
    }
  });
}

for (const languageMenu of document.querySelectorAll(".lang-switch")) {
  languageMenu.addEventListener("click", (event) => {
    if (event.target instanceof HTMLAnchorElement) {
      languageMenu.removeAttribute("open");
    }
  });
}

for (const gallery of document.querySelectorAll(".product-gallery")) {
  const mainImage = gallery.querySelector("[data-gallery-main]");
  if (!mainImage) continue;
  gallery.addEventListener("click", (event) => {
    const thumb = event.target instanceof Element ? event.target.closest("[data-gallery-thumb]") : null;
    if (!thumb) return;
    mainImage.src = thumb.dataset.galleryThumb || "";
    const selected = thumb.querySelector("img");
    if (selected) mainImage.alt = selected.alt;
    for (const item of gallery.querySelectorAll(".gallery-thumb")) {
      item.classList.toggle("active", item === thumb);
    }
  });
}

const forms = document.querySelectorAll("form[data-site-form]");
for (const form of forms) {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (!form.reportValidity()) return;
    const status = form.querySelector(".form-status");
    const email = form.dataset.contactEmail || "sales117@jianrunda.com";
    const chinese = document.documentElement.lang === "zh-CN";
    if (status) {
      status.textContent = chinese
        ? `信息已校验。当前站点尚未接入邮件服务，请将需求发送至 ${email}。`
        : `Your details are validated. Email delivery is not connected yet; please send your request to ${email}.`;
    }
  });
}
