const forms = document.querySelectorAll("form[data-site-form]");

for (const form of forms) {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (!form.reportValidity()) {
      return;
    }
    const status = form.querySelector(".form-status");
    if (status) {
      status.textContent = "Preview only: the submission endpoint is not configured yet.";
    }
  });
}
