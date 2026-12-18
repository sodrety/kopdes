package app

import (
	"embed"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed static/vendor/*.js static/images/*.png
var staticAssetFS embed.FS

const appCSS = `
.member-picker { position: relative; min-width: 0; }
.member-picker input { width: 100%; }
.password-visibility-toggle { display: flex; align-items: center; gap: 8px; }
.password-visibility-toggle input { width: auto; }
.auth-form-panel form > .password-visibility-toggle { color: var(--body); font-size: 13px; }
.auth-form-panel .password-visibility-toggle input { min-height: auto; padding: 0; }
.member-picker-results, .member-picker-status {
  position: absolute; top: 100%; left: 0; right: 0; z-index: 20;
  margin-top: 4px; border: 1px solid var(--line); border-radius: var(--radius-md);
  background: var(--canvas); box-shadow: 0 6px 18px #11182718;
}
.member-picker-results { max-height: 260px; overflow-y: auto; }
.member-picker-option { padding: 10px 12px; cursor: pointer; color: var(--ink); }
.member-picker-option:hover, .member-picker-option[aria-selected="true"] { background: var(--primary-pale); }
.member-picker-status { padding: 12px; color: var(--mute); }
.date-range-controls {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: end;
  gap: 10px;
  min-width: 0;
}
.date-range-controls > label { min-width: 0; }
.date-range-controls input[type="date"] { width: 100%; }
.filter-actions {
  display: flex;
  align-items: end;
  flex-wrap: nowrap;
  gap: 10px;
}
.filter-actions > * { margin: 0; white-space: nowrap; }
.filter-form .filter-actions button,
.filter-form .filter-actions .button-link { width: auto; justify-self: start; }
.profit-export-label { color: var(--heading); font-size: 12px; font-weight: 800; }
.notification-actions {
  display: inline-flex;
  align-items: center;
  flex-wrap: nowrap;
  gap: 8px;
  white-space: nowrap;
}
.notification-actions form { margin: 0; }
.notification-actions .button-link,
.notification-actions button { white-space: nowrap; }
:root {
  --primary: #0056b3;
  --primary-strong: #004494;
  --primary-pale: #e8f1ff;
  --pinjaman: #0891b2;
  --pinjaman-pale: #cffafe;
  --warning: #ffc107;
  --warning-strong: #92400e;
  --warning-pale: #fff3cd;
  --positive: #15803d;
  --positive-pale: #f0fdf4;
  --negative: #dc2626;
  --negative-pale: #fee2e2;
  --ink: #111827;
  --heading: #5a5c69;
  --body: #374151;
  --mute: #6b7280;
  --line: #d1d5db;
  --line-soft: #e5e7eb;
  --canvas: #ffffff;
  --canvas-soft: #f3f4f6;
  --canvas-tint: #f8f9fc;
  --sidebar: #ffffff;
  --public-dark: #343a40;
  --public-light: #f8f9fa;
  --radius-sm: 4px;
  --radius-md: 6px;
  --radius-lg: 8px;
  --radius-pill: 9999px;
  --surface-border: #e3e6f0;
  --surface-shadow: 0 4px 6px -1px rgba(0, 0, 0, 0.10), 0 2px 4px -1px rgba(0, 0, 0, 0.06);
}
* { box-sizing: border-box; }
body {
  margin: 0;
  background: var(--canvas-tint);
  color: var(--ink);
  font-family: Inter, system-ui, -apple-system, sans-serif;
  font-size: 15px;
  line-height: 22px;
}
.public-page,
.auth-page {
  font-family: Poppins, Inter, system-ui, -apple-system, sans-serif;
}
.public-page {
  background: #fff;
  color: var(--public-dark);
  overflow-x: hidden;
}
.public-container {
  width: min(1120px, calc(100% - 32px));
  margin: 0 auto;
}
.public-header {
  position: sticky;
  top: 0;
  z-index: 20;
  background: #fff;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.1);
}
.public-nav {
  min-height: 88px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
}
.public-logo {
  display: inline-flex;
  align-items: center;
  gap: 15px;
  color: var(--public-dark);
  text-decoration: none;
  font-size: 19px;
  font-weight: 700;
  white-space: nowrap;
}
.public-logo img {
  width: 64px;
  height: 64px;
  object-fit: contain;
}
.public-links {
  display: flex;
  align-items: center;
  gap: 24px;
}
.public-links a {
  color: var(--public-dark);
  text-decoration: none;
  font-size: 14px;
  font-weight: 600;
  white-space: nowrap;
}
.public-links a:hover {
  color: var(--primary);
}
.public-links .public-login,
.public-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-radius: var(--radius-pill);
  padding: 12px 30px;
  background: var(--primary);
  color: #fff;
  box-shadow: 0 5px 15px rgba(0, 86, 179, 0.3);
  text-decoration: none;
  font-size: 14px;
  font-weight: 700;
  transition: transform 180ms ease, box-shadow 180ms ease, background 180ms ease;
}
.public-links .public-login:hover,
.public-button:hover {
  transform: translateY(-3px);
  background: var(--primary-strong);
  color: #fff;
  box-shadow: 0 8px 20px rgba(0, 86, 179, 0.4);
}
.public-login svg,
.public-button svg {
  width: 17px;
  height: 17px;
}
.public-hero {
  position: relative;
  overflow: hidden;
  padding: 100px 0;
  background:
    radial-gradient(circle at 15% 15%, rgba(255, 193, 7, 0.10), transparent 28%),
    linear-gradient(135deg, rgba(0, 86, 179, 0.06), rgba(255, 255, 255, 0) 42%),
    #fff;
}
.public-hero-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(360px, 0.9fr);
  gap: 56px;
  align-items: center;
}
.public-eyebrow {
  margin: 0 0 16px;
  color: var(--primary);
  font-size: 15px;
  line-height: 22px;
  font-weight: 800;
  text-transform: uppercase;
}
.public-hero h1 {
  margin: 0 0 18px;
  color: var(--public-dark);
  font-size: 50px;
  line-height: 60px;
  font-weight: 800;
}
.public-hero h1 em {
  color: var(--primary);
  font-style: normal;
}
.public-hero h1 span {
  color: var(--warning);
}
.public-hero-copy > p:not(.public-eyebrow) {
  width: min(520px, 100%);
  margin: 0 0 24px;
  color: #4b5563;
  font-size: 17px;
  line-height: 28px;
}
.public-hero-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}
.public-hero-visual,
.public-about-visual,
.public-business-image,
.public-gallery-image {
  display: grid;
  place-items: center;
  background:
    radial-gradient(circle at 30% 20%, rgba(255, 193, 7, 0.34), transparent 22%),
    linear-gradient(145deg, rgba(0, 86, 179, 0.10), rgba(0, 86, 179, 0.22));
}
.public-hero-visual {
  min-height: 360px;
  position: relative;
  border-radius: 15px;
  box-shadow: 0 16px 42px rgba(0, 0, 0, 0.13);
}
.public-hero-visual img,
.public-about-visual img {
  width: min(220px, 58%);
  height: auto;
  filter: drop-shadow(0 16px 22px rgba(0, 0, 0, 0.14));
}
.public-hero-visual div {
  position: absolute;
  right: 24px;
  bottom: 24px;
  display: grid;
  gap: 2px;
  border-radius: 15px;
  padding: 16px 18px;
  background: #fff;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.10);
}
.public-hero-visual strong {
  color: var(--primary);
  font-size: 28px;
  line-height: 32px;
}
.public-hero-visual span {
  color: var(--body);
  font-size: 13px;
  font-weight: 700;
}
.public-section {
  padding: 84px 0;
  background: #fff;
}
.public-about {
  background: var(--public-light);
}
.public-section-heading {
  width: min(650px, 100%);
  margin: 0 auto 50px;
  text-align: center;
}
.public-section-heading-left {
  margin-inline: 0;
  text-align: left;
}
.public-section-heading h2 {
  position: relative;
  margin: 0;
  padding-bottom: 20px;
  color: var(--primary);
  font-size: 34px;
  line-height: 42px;
  font-weight: 800;
}
.public-section-heading h2::after {
  content: "";
  position: absolute;
  left: 50%;
  bottom: 0;
  width: 80px;
  height: 3px;
  transform: translateX(-50%);
  background: var(--warning);
}
.public-section-heading-left h2::after {
  left: 0;
  transform: none;
}
.public-section-heading em {
  color: var(--public-dark);
  font-style: normal;
}
.public-section-heading p {
  margin: 18px 0 0;
  color: var(--body);
  font-size: 17px;
  line-height: 28px;
}
.public-card-grid {
  display: grid;
  gap: 24px;
}
.public-feature-grid {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.public-two-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.public-feature-card,
.public-business-card,
.public-gallery-card {
  border: 0;
  border-radius: 15px;
  background: #fff;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.05);
  transition: transform 180ms ease, box-shadow 180ms ease;
}
.public-feature-card:hover,
.public-business-card:hover,
.public-gallery-card:hover {
  transform: translateY(-8px);
  box-shadow: 0 15px 35px rgba(0, 0, 0, 0.10);
}
.public-feature-card {
  min-height: 220px;
  padding: 30px;
  text-align: center;
}
.public-feature-card > svg {
  width: 42px;
  height: 42px;
  margin-bottom: 20px;
  color: var(--primary);
  stroke-width: 2;
}
.public-feature-card h3,
.public-business-card h3,
.public-gallery-card h3 {
  margin: 0 0 10px;
  color: var(--public-dark);
  font-size: 20px;
  line-height: 26px;
}
.public-feature-card p,
.public-feature-card li,
.public-business-card p,
.public-gallery-card p,
.public-about p,
.public-check-list {
  color: var(--body);
  font-size: 15px;
  line-height: 26px;
}
.public-vision-card ul {
  margin: 0;
  padding-left: 20px;
  text-align: left;
}
.public-about-grid {
  display: grid;
  grid-template-columns: minmax(320px, 0.9fr) minmax(0, 1.1fr);
  gap: 56px;
  align-items: center;
}
.public-about-visual {
  min-height: 320px;
  border-radius: 15px;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.08);
}
.public-check-list {
  display: grid;
  gap: 14px;
  margin: 24px 0 0;
  padding: 0;
  list-style: none;
  font-weight: 700;
}
.public-check-list li {
  display: flex;
  align-items: center;
  gap: 12px;
}
.public-check-list svg {
  width: 20px;
  height: 20px;
  color: var(--primary);
  flex: 0 0 20px;
}
.public-business-card {
  overflow: hidden;
}
.public-business-image {
  height: 200px;
  color: var(--primary);
}
.public-business-image svg,
.public-gallery-image svg {
  width: 70px;
  height: 70px;
  stroke-width: 1.7;
}
.public-business-card h3,
.public-business-card p {
  margin-left: 22px;
  margin-right: 22px;
}
.public-business-card h3 {
  margin-top: 22px;
}
.public-business-card p {
  margin-bottom: 24px;
}
.public-gallery-card {
  width: min(360px, 100%);
  margin: 0 auto;
  overflow: hidden;
}
.public-gallery-image {
  height: 210px;
  color: #fff;
  background: linear-gradient(135deg, var(--primary), #2a7bd4);
}
.public-gallery-card div:last-child {
  padding: 18px;
}
.public-gallery-card p {
  margin: 0;
  text-transform: uppercase;
}
.public-cta {
  text-align: center;
}
.public-footer {
  padding: 60px 0 20px;
  background: var(--public-dark);
  color: #fff;
}
.public-footer-grid {
  display: grid;
  grid-template-columns: 1.4fr 0.8fr 0.8fr 1fr;
  gap: 34px;
}
.public-footer h2 {
  margin: 0 0 18px;
  color: #fff;
  font-size: 18px;
  line-height: 24px;
}
.public-footer p,
.public-footer a {
  display: block;
  margin: 0 0 10px;
  color: #fff;
  font-size: 14px;
  line-height: 22px;
  text-decoration: none;
}
.public-footer a:hover {
  color: var(--warning);
}
.public-footer-bottom {
  width: min(1120px, calc(100% - 32px));
  margin: 34px auto 0;
  padding-top: 20px;
  border-top: 1px solid rgba(255, 255, 255, 0.1);
  display: flex;
  justify-content: space-between;
  gap: 18px;
  flex-wrap: wrap;
}
.auth-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 32px;
  background: linear-gradient(180deg, var(--primary) 10%, var(--primary-strong) 100%);
}
.auth-card, .summary-card {
  background: var(--canvas);
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  padding: 18px;
  box-shadow: none;
}
.auth-card {
  width: min(100%, 960px);
  display: grid;
  grid-template-columns: minmax(320px, 1fr) minmax(360px, 1fr);
  overflow: hidden;
  border: 0;
  padding: 0;
  border-radius: var(--radius-lg);
  box-shadow: 0 16px 36px rgba(0, 0, 0, 0.18);
}
.auth-visual {
  min-height: 520px;
  display: grid;
  place-items: center;
  align-content: center;
  gap: 22px;
  padding: 48px;
  background:
    linear-gradient(rgba(0, 86, 179, 0.54), rgba(0, 86, 179, 0.54)),
    radial-gradient(circle at 30% 20%, rgba(255, 193, 7, 0.42), transparent 22%),
    linear-gradient(135deg, var(--primary), var(--primary-strong));
  color: #fff;
  text-align: center;
}
.auth-visual img {
  width: 150px;
  height: auto;
  filter: drop-shadow(0 14px 20px rgba(0, 0, 0, 0.20));
}
.auth-visual div {
  display: grid;
  gap: 8px;
}
.auth-visual span {
  font-size: 28px;
  line-height: 34px;
  font-weight: 800;
}
.auth-visual strong {
  font-size: 16px;
  line-height: 24px;
}
.auth-form-panel {
  padding: 48px;
  background: #fff;
}
.auth-form-panel .language-form {
  margin: 0 0 18px;
}
.auth-form-panel form {
  gap: 16px;
}
.auth-form-panel form > label {
  color: transparent;
  font-size: 0;
}
.auth-form-panel input {
  min-height: 50px;
  border-radius: var(--radius-pill);
  padding: 14px 18px;
  font-size: 13px;
}
.auth-form-panel button {
  min-height: 48px;
  width: 100%;
  border-radius: var(--radius-pill);
  text-transform: uppercase;
  background: var(--primary);
}
.auth-form-panel button:hover {
  background: var(--primary-strong);
}
.remember-field {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--body) !important;
  font-size: 13px !important;
  font-weight: 600;
}
.remember-field input {
  width: auto;
  min-height: 0;
}
.auth-form-panel hr {
  margin: 22px 0;
  border: 0;
  border-top: 1px solid var(--line-soft);
}
.auth-small-link,
.auth-copyright {
  display: block;
  color: var(--primary);
  text-align: center;
  font-size: 13px;
  line-height: 21px;
  text-decoration: none;
}
.auth-copyright {
  margin: 20px 0 0;
  color: var(--mute);
}
h1 {
  margin: 0 0 10px;
  font-size: 30px;
  line-height: 36px;
  font-weight: 700;
}
form {
  display: grid;
  gap: 12px;
}
label {
  display: grid;
  gap: 6px;
  color: var(--body);
  font-size: 13px;
  font-weight: 600;
}
input, select {
	width: 100%;
	border: 1px solid var(--line);
	border-radius: var(--radius-md);
	padding: 9px 11px;
	color: var(--ink);
	font: inherit;
	background: var(--canvas);
}
input:focus, select:focus {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px rgba(0, 86, 179, 0.14);
  outline: none;
}
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: var(--radius-pill);
  min-height: 42px;
  padding: 10px 18px;
  background: var(--primary);
  color: var(--canvas);
  font: inherit;
  line-height: 20px;
  font-weight: 600;
  text-align: center;
  cursor: pointer;
}
.button-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-pill);
  min-height: 42px;
  padding: 10px 18px;
  background: var(--primary);
  color: var(--canvas);
  box-shadow: 0 5px 15px rgba(0, 86, 179, 0.20);
  font-weight: 700;
  line-height: 20px;
  text-align: center;
  text-decoration: none;
}
.button-link-secondary {
  background: var(--canvas);
  border: 1px solid var(--line);
  color: var(--primary);
  box-shadow: none;
}
.review-modal {
  position: fixed;
  inset: 0;
  z-index: 70;
  display: none;
  place-items: center;
  padding: 24px;
}
.review-modal:target {
  display: grid;
}
.review-modal-backdrop {
  position: absolute;
  inset: 0;
  background: rgba(17, 24, 39, 0.55);
}
.review-modal-card {
  position: relative;
  z-index: 1;
  width: min(820px, 100%);
  max-height: min(760px, calc(100vh - 48px));
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  padding: 22px;
  background: var(--canvas);
  box-shadow: 0 24px 64px rgba(15, 23, 42, 0.28);
}
.review-modal-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}
.review-modal-header h2 {
  margin: 0;
}
.review-modal-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  color: var(--body);
  font-size: 24px;
  line-height: 1;
  text-decoration: none;
}
button:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}
.button-secondary {
  background: var(--canvas);
  border: 1px solid var(--line);
  color: var(--primary);
}
.form-error {
  min-height: 20px;
  color: var(--negative);
}
.form-notice {
  margin: 0 0 16px;
  padding: 12px 14px;
  border: 1px solid var(--warning);
  border-radius: var(--radius-md);
  background: #fff8e1;
  color: var(--warning-strong);
}
.form-notice p {
  margin: 0;
}
.toast-region {
  position: fixed;
  top: 18px;
  right: 18px;
  z-index: 60;
  display: grid;
  gap: 10px;
  width: min(360px, calc(100vw - 32px));
  pointer-events: none;
}
.toast {
  border: 1px solid var(--line);
  border-left-width: 4px;
  border-radius: var(--radius-md);
  padding: 12px 14px;
  background: var(--canvas);
  color: var(--ink);
  box-shadow: 0 18px 40px rgba(15, 23, 42, 0.16);
  font-size: 14px;
  line-height: 20px;
  font-weight: 700;
  animation: toast-in 180ms ease-out;
}
.toast-success {
  border-left-color: var(--positive);
}
.toast-error {
  border-left-color: var(--negative);
}
.toast-exit {
  animation: toast-out 180ms ease-in forwards;
}
@keyframes toast-in {
  from {
    opacity: 0;
    transform: translateY(-8px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
@keyframes toast-out {
  to {
    opacity: 0;
    transform: translateY(-8px);
  }
}
.form-section {
  display: grid;
  gap: 12px;
  border-top: 1px solid var(--line);
  padding-top: 14px;
}
.form-section h3 {
  margin: 0;
  font-size: 16px;
  line-height: 24px;
}
.filter-form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: end;
  gap: 10px;
  margin-bottom: 14px;
}
.member-search-form {
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  max-width: 560px;
}
.filter-form > label {
  min-width: 0;
}
.filter-form input,
.filter-form select {
  min-width: 0;
}
.section-heading-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 14px;
}
.section-heading-row h2 {
  margin: 0;
}
.button-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.journal-line-groups {
  display: grid;
  grid-template-columns: repeat(2, minmax(210px, 1fr));
  gap: 10px;
  min-width: 460px;
}
.journal-line-group {
  display: grid;
  align-content: start;
  gap: 5px;
  min-width: 0;
  padding: 8px 10px;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--canvas-soft);
}
.journal-line-group-debit {
  border-top: 3px solid var(--primary);
}
.journal-line-group-credit {
  border-top: 3px solid var(--pinjaman);
}
.journal-line-group-title {
  color: var(--mute);
  font-size: 11px;
  line-height: 16px;
  text-transform: uppercase;
}
.journal-line-item {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  font-size: 12px;
  line-height: 18px;
}
.journal-line-item span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.journal-line-item strong {
  flex: 0 0 auto;
  white-space: nowrap;
}
.journal-balance-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 20px;
  margin: 14px 0;
  padding: 12px 14px;
  border: 1px solid var(--negative);
  border-radius: var(--radius-md);
  background: var(--negative-pale);
}
.journal-balance-summary > div {
  display: grid;
  gap: 2px;
  color: var(--body);
  font-size: 12px;
}
.journal-balance-summary > div strong {
  color: var(--ink);
  font-size: 14px;
}
.journal-balance-summary p {
  margin: 0 0 0 auto;
  color: var(--negative);
  font-weight: 700;
}
.journal-balance-summary[data-idle="true"] {
  border-color: var(--line);
  background: var(--canvas-soft);
}
.journal-balance-summary[data-balanced="true"] {
  border-color: var(--positive);
  background: var(--positive-pale);
}
.journal-balance-summary[data-balanced="true"] p {
  color: #15803d;
}
.member-export-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.member-export-card {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
  padding: 18px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: linear-gradient(135deg, #fff 0%, #f8fbff 100%);
}
.member-export-card-icon {
  display: grid;
  place-items: center;
  flex: 0 0 44px;
  width: 44px;
  height: 44px;
  border-radius: 12px;
  background: var(--primary-pale);
  color: var(--primary);
}
.member-export-card-icon svg {
  width: 22px;
  height: 22px;
}
.member-export-card-body {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 8px;
}
.member-export-card-body h3 {
  margin: 0;
  color: var(--ink);
  font-size: 16px;
  line-height: 22px;
}
.member-export-card-body .field-help {
  min-height: 42px;
  margin: 0;
}
.member-export-button {
  justify-self: start;
  gap: 8px;
  margin-top: 4px;
}
.member-export-button svg {
  width: 16px;
  height: 16px;
}
.form-grid {
  display: grid;
  gap: 12px;
}
.form-grid-two {
  grid-template-columns: repeat(2, minmax(180px, 1fr));
}
.filter-form button {
  align-self: end;
  justify-self: start;
  white-space: normal;
}
.filter-form .button-link {
  align-self: end;
  justify-self: start;
  white-space: normal;
}
.nav-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 24px;
  background: var(--canvas);
}
.brand-mark {
  display: inline-flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  color: var(--ink);
}
.brand-logo {
  width: 48px;
  height: 48px;
  flex: 0 0 48px;
  object-fit: contain;
}
.brand-text {
  display: grid;
  gap: 2px;
  min-width: 0;
}
.brand-name {
  font-size: 18px;
  line-height: 22px;
  font-weight: 800;
  overflow-wrap: anywhere;
}
.brand-subtitle {
  color: var(--body);
  font-size: 12px;
  line-height: 16px;
  font-weight: 700;
  text-transform: uppercase;
  white-space: nowrap;
}
.auth-card .brand-mark {
  justify-content: center;
  margin-bottom: 18px;
  text-align: center;
}
.auth-card .brand-logo {
  width: 72px;
  height: 72px;
  flex-basis: 72px;
}
.auth-card .brand-name {
  font-size: 24px;
  line-height: 30px;
}
.auth-card .brand-subtitle {
  color: var(--mute);
}
.admin-shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr);
  background: var(--canvas-tint);
  transition: grid-template-columns 160ms ease;
}
.sidebar-collapsed .admin-shell {
  grid-template-columns: 84px minmax(0, 1fr);
}
.admin-sidebar {
  position: sticky;
  top: 0;
  height: 100vh;
  display: flex;
  flex-direction: column;
  gap: 0;
  padding: 0 16px 16px;
  background: linear-gradient(180deg, var(--primary) 10%, var(--primary-strong) 100%);
  border-right: 0;
  color: #fff;
  overflow: hidden;
}
.sidebar-brand {
  min-width: 0;
  min-height: 70px;
  padding: 0;
  border-bottom: 1px solid rgba(255, 255, 255, 0.18);
  color: #fff;
  justify-content: flex-start;
}
.admin-sidebar .brand-logo {
  width: 28px;
  height: 28px;
  flex-basis: 28px;
}
.admin-sidebar .brand-name {
  font-size: 17px;
  line-height: 22px;
  letter-spacing: 0.04em;
}
.admin-sidebar .brand-name,
.admin-sidebar .brand-subtitle {
  color: #fff;
}
.admin-sidebar .brand-subtitle {
  display: none;
}
.sidebar-collapsed .sidebar-brand {
  justify-content: center;
}
.sidebar-collapsed .brand-logo {
  width: 42px;
  height: 42px;
  flex-basis: 42px;
}
.sidebar-collapsed .brand-text {
  display: none;
}
.sidebar-nav {
  display: grid;
  flex: 1 1 auto;
  gap: 0;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding-top: 10px;
}
.sidebar-nav-group {
  display: grid;
  gap: 6px;
  padding: 12px 0 14px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.18);
}
.sidebar-group-label {
  color: rgba(255, 255, 255, 0.48);
  font-size: 11px;
  line-height: 16px;
  font-weight: 800;
  letter-spacing: 0;
  text-transform: uppercase;
  padding: 0;
}
.sidebar-link {
  display: flex;
  align-items: center;
  gap: 10px;
  border-radius: var(--radius-lg);
  padding: 9px 0;
  border-left: 0;
  color: rgba(255, 255, 255, 0.74);
  text-decoration: none;
  font-size: 14px;
  line-height: 20px;
  font-weight: 600;
  white-space: nowrap;
}
.sidebar-link:hover {
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
}
.sidebar-icon {
  width: 16px;
  height: 16px;
  flex: 0 0 16px;
  stroke-width: 2.2;
  opacity: 0.58;
}
.sidebar-label {
  overflow: hidden;
  text-overflow: ellipsis;
}
.sidebar-link.active {
  background: transparent;
  color: #fff;
  box-shadow: none;
}
.sidebar-link.active .sidebar-icon {
  opacity: 1;
}
.sidebar-link.disabled {
  color: rgba(255, 255, 255, 0.38);
  cursor: default;
}
.sidebar-collapsed .sidebar-link {
  justify-content: center;
  padding: 12px;
  overflow: hidden;
}
.sidebar-collapsed .sidebar-label {
  display: none;
}
.sidebar-collapsed .sidebar-nav {
  gap: 12px;
}
.sidebar-collapsed .sidebar-nav-group {
  gap: 6px;
}
.sidebar-collapsed .sidebar-group-label {
  display: none;
}
.admin-topbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  min-height: 70px;
  margin: -24px -24px 28px;
  padding: 14px 24px;
  background: #fff;
  box-shadow: 0 2px 10px rgba(58, 59, 69, 0.12);
}
.sidebar-toggle {
  width: 38px;
  height: 38px;
  min-height: 38px;
  display: inline-grid;
  place-items: center;
  border-radius: var(--radius-pill);
  padding: 0;
  background: var(--canvas);
  border: 1px solid var(--surface-border);
  color: var(--primary);
}
.logout-form {
  display: block;
}
.language-form {
  display: block;
}
.language-form label {
  display: flex;
  align-items: center;
  gap: 8px;
}
.language-form select {
  width: auto;
  min-width: 150px;
  border-radius: var(--radius-pill);
  padding: 7px 10px;
  font-size: 14px;
  line-height: 20px;
}
.member-shell {
  width: min(1120px, 100%);
  margin: 0 auto;
  padding: 30px 24px 44px;
  color: var(--ink);
}
.member-topbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  margin: 0 -24px 34px;
  padding: 16px 24px;
  flex-wrap: wrap;
  background: #fff;
  box-shadow: 0 2px 10px rgba(58, 59, 69, 0.12);
}
.member-topbar .sidebar-brand {
  min-height: 0;
  border-bottom: 0;
}
.member-topbar .brand-logo {
  width: 42px;
  height: 42px;
  flex-basis: 42px;
}
.member-topbar .brand-name {
  color: var(--heading);
  font-size: 17px;
  line-height: 22px;
  letter-spacing: 0;
}
.member-topbar .brand-subtitle {
  color: var(--mute);
}
.member-topbar .logout-form {
  margin-left: auto;
}
.member-nav {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}
.member-nav a {
  border-radius: var(--radius-pill);
  padding: 8px 14px;
  background: var(--canvas);
  border: 1px solid var(--line);
  color: var(--primary);
  text-decoration: none;
  font-size: 14px;
  line-height: 20px;
  font-weight: 700;
  white-space: nowrap;
}
.member-nav a:hover {
  border-color: #c7d4f6;
  background: var(--primary-pale);
  color: var(--primary-strong);
}
.member-dashboard-shell .member-nav a[href="/member/dashboard"],
.member-profile-shell .member-nav a[href="/member/profile"],
.member-withdrawal-requests-shell .member-nav a[href="/member/withdrawal-requests"],
.member-loan-requests-shell .member-nav a[href="/member/loan-requests"] {
  border-color: var(--primary);
  background: var(--primary);
  color: #fff;
  box-shadow: 0 5px 15px rgba(0, 86, 179, 0.20);
}
.member-shell .language-form select {
  border-color: var(--line);
}
.member-shell .button-secondary {
  border-color: var(--line);
  background: #fff;
  color: var(--primary);
}
.member-shell .button-secondary:hover {
  border-color: var(--primary);
  background: var(--primary-pale);
  color: var(--primary-strong);
}
.member-shell .page-header h1 {
  color: var(--heading);
}
.member-shell .page-header p {
  color: var(--mute);
}
.member-shell .panel,
.member-shell .summary-card {
  border-color: var(--surface-border);
  border-radius: var(--radius-lg);
  box-shadow: var(--surface-shadow);
}
.member-shell .panel > h2 {
  color: var(--primary);
  background: #fff;
}
.member-profile-shell .page-header p {
  display: none;
}
.profile-identity-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 28px;
  min-height: 144px;
  padding: 24px 28px;
  border: 1px solid var(--surface-border);
  border-left: 5px solid var(--primary);
  border-radius: var(--radius-lg);
  background: linear-gradient(135deg, #fff 0%, #f8fbff 100%);
  box-shadow: var(--surface-shadow);
}
.profile-identity-main {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}
.profile-avatar {
  display: grid;
  place-items: center;
  flex: 0 0 64px;
  width: 64px;
  height: 64px;
  border-radius: var(--radius-pill);
  background: var(--primary-pale);
  color: var(--primary);
}
.profile-avatar svg {
  width: 30px;
  height: 30px;
}
.profile-identity-copy {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.profile-identity-label,
.profile-identity-meta span {
  color: var(--body);
  font-size: 12px;
  line-height: 16px;
  font-weight: 700;
  text-transform: uppercase;
}
.profile-identity-copy h2 {
  margin: 0;
  color: var(--heading);
  font-size: 24px;
  line-height: 30px;
  overflow-wrap: anywhere;
}
.profile-identity-copy strong {
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
}
.profile-identity-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(120px, 1fr));
  gap: 28px;
  min-width: 300px;
  padding-left: 28px;
  border-left: 1px solid #dbe3f0;
}
.profile-identity-meta div {
  display: grid;
  align-content: center;
  gap: 6px;
}
.profile-identity-meta strong {
  color: var(--heading);
  font-size: 16px;
  line-height: 22px;
  overflow-wrap: anywhere;
}
.member-profile-shell .profile-summary-grid {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.profile-secondary-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(320px, 0.95fr);
  gap: 16px;
  align-items: start;
}
.profile-secondary-grid > .panel {
  min-width: 0;
}
.profile-details-panel .detail-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-content: start;
  margin: 20px;
}
.profile-bank-panel {
  align-self: start;
}
.member-shell th,
.member-shell tbody tr:hover {
  background: var(--canvas-tint);
}
.page-shell {
  width: 100%;
  margin: 0;
  padding: 24px 24px 48px;
}
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 22px;
}
.page-header h1 {
  color: var(--heading);
  font-size: 28px;
  line-height: 36px;
  font-weight: 700;
}
.page-header p {
  margin: 0;
  color: var(--mute);
  text-align: right;
}
.page-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}
.page-shell > section + section,
.member-shell > section + section {
  margin-top: 16px;
}
.summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 18px;
}
.cash-summary-section {
  display: grid;
  gap: 12px;
  padding: 18px;
  border: 1px solid #d7e5ff;
  border-radius: var(--radius-lg);
  background: linear-gradient(135deg, #f4f8ff 0%, #edf4ff 100%);
}
.cash-summary-primary,
.cash-summary-secondary {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.cash-summary-primary .summary-card {
  min-height: 112px;
}
.cash-summary-secondary .summary-card {
  min-height: 82px;
  padding: 16px 60px 16px 16px;
  background: rgba(255, 255, 255, 0.82);
  box-shadow: none;
}
.cash-summary-secondary .summary-card strong {
  font-size: 22px;
  line-height: 28px;
}
.cash-summary-secondary .summary-card-icon {
  right: 14px;
  width: 34px;
  height: 34px;
  padding: 8px;
}
.chart-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 18px;
}
.dashboard-line-grid {
  display: grid;
  grid-template-columns: minmax(520px, 2.05fr) minmax(340px, 1fr);
  gap: 18px;
  align-items: stretch;
}
.chart-panel {
  display: grid;
  gap: 12px;
}
.chart-panel h2 {
  margin: 0;
}
.bar-chart {
  display: grid;
  gap: 12px;
}
.report-chart-shell {
  min-width: 0;
}
.report-chart-visual {
  position: relative;
  width: 100%;
  min-height: 260px;
}
.report-bar-chart-visual {
  height: 280px;
}
.report-line-chart-visual {
  height: 300px;
}
.report-chart-canvas {
  display: block;
  width: 100% !important;
  height: 100% !important;
}
.chart-data {
  display: none;
}
.line-chart-card {
  display: grid;
  grid-template-rows: auto minmax(280px, 1fr);
  overflow: hidden;
  min-width: 0;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: #fff;
  box-shadow: var(--surface-shadow);
}
.line-chart-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 52px;
  padding: 0 22px;
  background: #fff;
  border-bottom: 1px solid var(--surface-border);
}
.line-chart-header h2 {
  margin: 0;
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
  font-weight: 800;
}
.line-chart-header span {
  color: #bcc9d8;
  font-size: 24px;
  line-height: 1;
}
.line-chart-body {
  min-width: 0;
}
.chart-simpanan {
  --chart-color: #5b7cf0;
}
.chart-pinjaman {
  --chart-color: #24c68a;
}
.chart-warning {
  --chart-color: #f59e0b;
}
.chart-danger {
  --chart-color: #dc2626;
}
.summary-card {
  position: relative;
  display: grid;
  gap: 8px;
  min-height: 96px;
  padding: 22px 72px 20px 20px;
  border: 1px solid var(--surface-border);
  border-left: 4px solid var(--primary);
  border-radius: var(--radius-lg);
  box-shadow: var(--surface-shadow);
}
.summary-card-icon {
  display: grid;
  place-items: center;
  position: absolute;
  right: 18px;
  top: 50%;
  width: 42px;
  height: 42px;
  padding: 10px;
  border-radius: var(--radius-pill);
  transform: translateY(-50%);
  background: var(--primary);
  color: #fff;
  opacity: 0.92;
}
.summary-card-icon svg {
  width: 100%;
  height: 100%;
}
.summary-card span {
  color: var(--primary);
  font-size: 12px;
  line-height: 16px;
  font-weight: 700;
  text-transform: uppercase;
}
.summary-card strong {
	font-size: 30px;
	line-height: 36px;
	font-weight: 700;
  color: var(--heading);
}
.page-shell .summary-grid .summary-card {
  min-width: 0;
}
.page-shell .summary-grid .summary-card strong {
  min-width: 0;
  max-width: 100%;
  font-size: clamp(14px, 1.15vw, 17px);
  line-height: 1.3;
  overflow-wrap: break-word;
  word-break: normal;
}
.summary-grid .summary-card:nth-child(2) {
  border-left-color: var(--positive);
}
.summary-grid .summary-card:nth-child(2) .summary-card-icon {
  background: var(--positive);
}
.summary-grid .summary-card:nth-child(2) span {
  color: var(--positive);
}
.summary-grid .summary-card:nth-child(3) {
  border-left-color: var(--pinjaman);
}
.summary-grid .summary-card:nth-child(3) .summary-card-icon {
  background: var(--pinjaman);
}
.summary-grid .summary-card:nth-child(3) span {
  color: var(--pinjaman);
}
.summary-grid .summary-card:nth-child(4) {
  border-left-color: var(--warning);
}
.summary-grid .summary-card:nth-child(4) .summary-card-icon {
  background: var(--warning);
}
.summary-grid .summary-card:nth-child(4) span {
  color: var(--warning-strong);
}
.summary-grid .summary-card:nth-child(5) {
  border-left-color: var(--primary);
}
.summary-grid .summary-card:nth-child(5) .summary-card-icon {
  background: var(--primary);
}
.summary-grid .summary-card:nth-child(6) {
  border-left-color: var(--mute);
}
.summary-grid .summary-card:nth-child(6) .summary-card-icon {
  background: var(--mute);
}
.dashboard-home-grid {
  display: grid;
  grid-template-columns: minmax(520px, 1.55fr) minmax(280px, 0.75fr);
  gap: 18px;
  align-items: start;
}
.panel-header {
  min-height: 52px;
  display: flex;
  align-items: center;
  padding: 0 20px;
  background: #fff;
  border-bottom: 1px solid var(--surface-border);
}
.panel-header h2 {
  margin: 0;
}
.dashboard-activity-card .table-scroll {
  margin: 0;
}
.dashboard-activity-card td:nth-child(4),
.dashboard-activity-card th:nth-child(4) {
  text-align: right;
}
.dashboard-quick-list {
  display: grid;
  gap: 10px;
  margin: 20px;
}
.dashboard-quick-list a {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 46px;
  padding: 0 14px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: var(--canvas-tint);
  color: var(--heading);
  text-decoration: none;
  font-size: 14px;
  font-weight: 700;
}
.dashboard-quick-list a:hover {
  border-color: #c7d4f6;
  background: var(--primary-pale);
  color: var(--primary);
}
.dashboard-quick-list svg {
  width: 18px;
  height: 18px;
  color: var(--primary);
}
a {
  color: var(--ink);
  font-weight: 600;
}
.two-column {
  display: grid;
  grid-template-columns: minmax(280px, 0.8fr) minmax(320px, 1.2fr);
  gap: 16px;
  align-items: start;
}
.panel {
  background: var(--canvas);
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  padding: 0;
  overflow: hidden;
  box-shadow: var(--surface-shadow);
}
.cash-manual-panel {
  border-top: 4px solid var(--primary);
}
.cash-manual-panel .section-heading-row,
.cash-transactions-panel > .section-heading-row {
  padding-bottom: 16px;
  border-bottom: 1px solid var(--line-soft);
}
.cash-transactions-panel {
  border-top: 4px solid #64748b;
}
.cash-tools-grid {
  display: grid;
  grid-template-columns: minmax(260px, 0.72fr) minmax(0, 1.28fr);
  gap: 12px;
  margin: 0 20px 20px;
}
.cash-tool-panel {
  min-width: 0;
  padding: 16px;
  border: 1px solid #dfe6f0;
  border-radius: var(--radius-md);
  background: #f8faff;
}
.cash-tool-panel .filter-form {
  margin-bottom: 0;
}
.cash-bulk-form {
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
}
.cash-bulk-form .field-help {
  grid-column: 1 / -1;
  margin: 0;
}
.cash-bulk-panel .form-error {
  margin: 8px 0 0;
}
.cash-filter-form {
  grid-template-columns: repeat(2, minmax(140px, 1fr));
}
.cash-filter-form .date-range-controls { grid-column: 1 / -1; }
.cash-filter-form button,
.cash-filter-form .button-link {
  align-self: end;
}
.cash-results-panel {
  margin: 0 20px 20px;
  overflow: hidden;
  border: 1px solid #dfe6f0;
  border-radius: var(--radius-md);
  background: var(--canvas);
}
.cash-results-panel > .table-scroll {
  margin: 0;
}
.cash-results-panel > .empty-state {
  margin: 20px;
}
.cash-results-panel > .table-pagination {
  margin: 12px 16px 16px;
}
.narrow-panel {
  max-width: 560px;
}
.page-shell > .panel.form-panel:not(:has(.table-scroll)) {
  max-width: 760px;
}
.page-shell > .accounting-mapping-form-panel {
  max-width: 760px;
}
.tagihan-period-panel,
.tagihan-suspension-panel {
  padding: 0;
}
.tagihan-period-header,
.tagihan-suspension-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin: 0;
  padding: 16px 20px;
}
.tagihan-period-header {
  gap: 20px;
}
.tagihan-period-header h2,
.tagihan-suspension-header h2 {
  margin: 0;
}
.tagihan-period-form {
  display: grid;
  grid-template-columns: minmax(180px, 260px) auto;
  align-items: end;
  gap: 12px;
  width: min(720px, 100%);
  margin: 0 0 0 auto;
}
.tagihan-period-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.tagihan-period-actions > button,
.tagihan-period-actions > .button-link {
  min-height: 42px;
  white-space: nowrap;
}
.panel > .tagihan-import-guidance,
.panel > .tagihan-config-details,
.panel > .tagihan-import-form {
  margin: 12px 20px;
}
.tagihan-import-guidance {
  border: 1px solid var(--line-soft);
  border-left: 3px solid var(--primary);
  border-radius: var(--radius-md);
  padding: 12px 14px;
  background: var(--canvas-soft);
  color: var(--body);
  font-size: 13px;
  line-height: 19px;
}
.tagihan-import-guidance p {
  margin: 0;
}
.tagihan-import-guidance p + p {
  margin-top: 8px;
}
.tagihan-config-details {
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--canvas);
}
.tagihan-config-details > summary,
.tagihan-suspension-history > summary {
  color: var(--heading);
  font-weight: 700;
  cursor: pointer;
}
.tagihan-config-details > summary {
  padding: 10px 14px;
}
.tagihan-config-details[open] > summary {
  border-bottom: 1px solid var(--line-soft);
}
.tagihan-config-content {
  display: grid;
  gap: 8px;
  padding: 10px 14px 12px;
}
.tagihan-config-content p {
  margin: 0;
}
.tagihan-read-only {
  width: max-content;
  border-radius: var(--radius-pill);
  padding: 2px 8px;
  background: var(--canvas-soft);
  color: var(--mute);
  font-size: 12px;
  line-height: 18px;
  font-weight: 700;
}
.tagihan-suspension-header {
  border-bottom: 1px solid var(--line-soft);
}
.tagihan-suspension-header button {
  flex: 0 0 auto;
}
.tagihan-suspension-panel > .tagihan-suspension-history {
  margin: 0 20px 20px;
  border-top: 1px solid var(--line-soft);
  padding-top: 14px;
}
.tagihan-suspension-history > summary {
  padding: 4px 0;
}
.tagihan-suspension-history[open] > .table-scroll {
  margin-top: 12px;
}
.tagihan-preview-panel th,
.tagihan-preview-panel td {
  padding: 10px 14px;
}
.tagihan-preview-panel th:nth-child(n+3):nth-child(-n+9) {
  text-align: right;
}
.tagihan-preview-panel td:first-child,
.tagihan-preview-panel td:nth-child(n+3):nth-child(-n+9) {
  white-space: nowrap;
}
.tagihan-preview-panel td:nth-child(n+3):nth-child(-n+9) {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.accounting-mapping-table select[name="transaction_type"] {
  min-width: 150px;
}
.accounting-mapping-table select[name="component"] {
  min-width: 240px;
}
.accounting-mapping-table select[name="category"] {
  min-width: 160px;
}
.accounting-mapping-table select[name="loan_type"] {
  min-width: 245px;
}
.accounting-mapping-table select[name="coa_code"] {
  min-width: 240px;
}
.accounting-mapping-table input[type="date"] {
  min-width: 140px;
}
.reference-value {
  display: inline-block;
  max-width: min(28vw, 320px);
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: bottom;
  white-space: nowrap;
}
.dashboard-activity-card .reference-value {
  display: block;
}
h2 {
  margin: 0;
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
  font-weight: 700;
}
.panel > h2 {
  min-height: 52px;
  display: flex;
  align-items: center;
  padding: 0 20px;
  border-bottom: 1px solid var(--surface-border);
}
.panel > :not(h2) {
  margin: 20px;
}
.panel > .table-scroll {
  margin: 0;
}
.journal-warning, #generated-edit {
  width: min(540px, 92vw);
  max-height: 88vh;
  border: 0;
  border-top: 4px solid #b42318;
  border-radius: var(--radius-lg);
  padding: 24px;
  color: var(--heading);
  overflow-wrap: anywhere;
}
#generated-edit { border-top-color: var(--primary); }
.journal-warning::backdrop, #generated-edit::backdrop { background: rgb(15 23 42 / 55%); }
.journal-warning form, #generated-edit form { display: grid; gap: 16px; margin-top: 12px; }
.journal-warning input[type=checkbox] { width: auto; min-height: auto; }
.journal-warning button[type=submit] { background: #b42318; }
#journal-entry-form > summary {
  margin: 0;
  padding: 16px 20px;
  color: var(--primary);
  cursor: pointer;
}
#journal-entry-form[open] > summary {
  border-bottom: 1px solid var(--surface-border);
}
.panel > h2 + .table-scroll {
  margin-top: 0;
}
.panel > h2 + form,
.panel > h2 + .filter-form {
  margin-top: 20px;
}
.panel > .empty-state {
  margin: 20px;
}
.cash-transactions-panel > .cash-tools-grid {
  margin: 0 20px 20px;
}
.cash-transactions-panel > .cash-results-panel {
  margin: 0 20px 20px;
}
table {
  width: 100%;
  border-collapse: collapse;
}
.table-scroll {
  width: 100%;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
}
.table-scroll table {
  min-width: 560px;
}
th, td {
  padding: 12px 20px;
  border-bottom: 1px solid var(--line-soft);
  text-align: left;
  vertical-align: top;
}
th {
  background: var(--canvas-tint);
  color: #6e707e;
  font-size: 12px;
  line-height: 16px;
  font-weight: 800;
  text-transform: uppercase;
}
.table-sort-button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-height: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: inherit;
  text-transform: inherit;
  cursor: pointer;
}
.table-sort-button::after {
  content: "-";
  color: var(--mute);
  font-size: 11px;
  line-height: 1;
}
.table-sort-button[aria-sort="ascending"]::after {
  content: "^";
  color: var(--primary);
}
.table-sort-button[aria-sort="descending"]::after {
  content: "v";
  color: var(--primary);
}
.table-pagination {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin: 12px 20px 20px;
  color: var(--body);
  font-size: 13px;
  font-weight: 700;
}
.table-pagination button {
  min-height: 34px;
  padding: 7px 10px;
}
.table-pagination button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
tbody tr:hover {
  background: var(--canvas-tint);
}
.historical-adjustment-row {
  background: var(--negative-pale);
  color: var(--negative);
}
.historical-suspension-row {
  background: var(--warning-pale);
}
td:nth-child(n+2):not(.review-cell) {
  font-variant-numeric: tabular-nums;
}
.table-muted {
  color: var(--mute);
  font-size: 13px;
}
.table-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.table-actions button,
.table-actions .button-link {
  min-height: 36px;
  padding: 7px 10px;
  font-size: 13px;
}
.table-actions > form {
  min-width: 0;
  margin: 0;
}
.table-scroll td > form {
  min-width: 0;
  margin: 0;
}
.table-scroll td > form > button {
  justify-self: start;
}
.review-cell {
	min-width: 120px;
}
.deactivation-review-actions {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
  align-items: start;
  gap: 24px;
  margin-top: 20px;
  padding-top: 20px;
  border-top: 1px solid var(--line-soft);
}
.deactivation-review-actions > form {
  min-width: 0;
  align-content: start;
}
.deactivation-review-actions button {
  justify-self: start;
}
.deactivation-payout-method {
  display: grid;
  gap: 12px;
  min-width: 0;
  margin: 0;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}
.deactivation-payout-method legend {
  padding: 0 6px;
  color: var(--body);
  font-size: 13px;
  font-weight: 600;
}
.deactivation-payout-option {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.deactivation-payout-option input[type="radio"] {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  margin: 0;
  padding: 0;
  accent-color: var(--primary);
}
.deactivation-payout-method .field-help {
  margin: 0;
}
.review-action label {
	gap: 4px;
	font-size: 12px;
	line-height: 16px;
}
.inline-approval-form {
	display: grid;
	grid-template-columns: minmax(112px, 1fr) minmax(80px, 0.6fr);
	gap: 8px;
	min-width: 240px;
}
.inline-approval-form .table-actions {
	grid-column: 1 / -1;
}
.inline-approval-form input {
	border-radius: var(--radius-sm);
	padding: 7px 9px;
	font-size: 13px;
}
.inline-rejection-form {
	display: grid;
	grid-template-columns: minmax(160px, 1fr) auto;
	gap: 8px;
	min-width: 240px;
	margin-top: 8px;
}
.inline-rejection-form input {
	border-radius: var(--radius-sm);
	padding: 7px 9px;
	font-size: 13px;
}
.inline-rejection-form button {
	padding: 7px 10px;
	font-size: 13px;
}
.review-modal-actions {
  display: grid;
  gap: 12px;
  margin-top: 18px;
}
.review-modal-actions .inline-approval-form,
.review-modal-actions .inline-rejection-form {
  min-width: 0;
}
.review-approval-history {
  margin-top: 18px;
}
.review-approval-history h3 {
  margin: 0 0 8px;
  font-size: 16px;
  line-height: 22px;
}
.review-approval-history ol {
  margin: 0;
  padding-left: 20px;
}
.inline-repayment-form {
	display: grid;
	grid-template-columns: repeat(2, minmax(112px, 1fr));
	gap: 8px;
	min-width: 260px;
}
.inline-repayment-form input {
	border-radius: var(--radius-sm);
	padding: 7px 9px;
	font-size: 13px;
}
.inline-repayment-form button {
	grid-column: 1 / -1;
	padding: 7px 10px;
	font-size: 13px;
}
.status-badge {
	display: inline-flex;
  border-radius: var(--radius-pill);
  padding: 3px 9px;
  background: var(--primary-pale);
  color: var(--primary-strong);
  font-size: 12px;
  line-height: 16px;
  font-weight: 700;
}
.status-pending {
  background: var(--warning-pale);
  color: var(--warning-strong);
}
.status-approved,
.status-active {
  background: var(--primary-pale);
  color: var(--primary-strong);
}
.status-rejected,
.status-inactive,
.status-suspended {
  background: var(--negative-pale);
  color: var(--negative);
}
.empty-state {
  color: var(--mute);
}
.detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 16px;
}
.detail-grid div {
  display: grid;
  gap: 8px;
}
.detail-grid span {
  color: var(--body);
  font-size: 13px;
  font-weight: 600;
}
.review-detail-grid {
  padding-bottom: 18px;
  border-bottom: 1px solid var(--line-soft);
}
.balance-statement td:last-child {
  text-align: right;
  font-weight: 700;
}
.balance-positive {
  color: var(--primary-strong);
}
.balance-negative {
  color: var(--pinjaman);
}
.balance-warning {
  color: var(--warning-strong);
}
.balance-total-row td {
  border-top: 2px solid var(--line);
  border-bottom: 0;
  background: var(--canvas-soft);
  font-weight: 800;
}
.balance-report-card {
  margin-top: 4px;
  overflow: hidden;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: #fff;
  box-shadow: var(--surface-shadow);
}
.balance-report-card-header {
  min-height: 60px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 0 20px;
  background: #fff;
  border-bottom: 1px solid var(--surface-border);
}
.balance-report-card-header h2 {
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
}
.balance-export-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}
.balance-export-actions .button-link-secondary {
  border-color: var(--line);
  background: #fff;
  color: var(--primary);
  box-shadow: none;
}
.balance-export-form {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}
.balance-export-form label {
  width: 148px;
  gap: 4px;
  font-size: 11px;
}
.balance-export-form input {
  padding: 8px;
}
.balance-export-form button {
  white-space: nowrap;
  padding: 9px 14px;
}
.balance-report-card-body {
  display: grid;
  gap: 24px;
  padding: 20px;
}
.balance-filter-card {
  border-left: 4px solid var(--pinjaman);
  border-radius: var(--radius-lg);
  padding: 20px;
  background: #fff;
  box-shadow: inset 0 0 0 1px var(--surface-border);
}
.balance-filter-card h3,
.balance-detail-card h3,
.balance-meta-card h3 {
  margin: 0 0 16px;
  color: var(--pinjaman);
  font-size: 14px;
  line-height: 20px;
  font-weight: 700;
}
.balance-filter-form {
  display: grid;
  grid-template-columns: repeat(3, minmax(160px, 1fr)) auto auto;
  align-items: end;
  gap: 18px;
}
.balance-filter-form input,
.balance-filter-form select {
  border-color: var(--line);
  border-radius: var(--radius-md);
  min-height: 40px;
}
.balance-filter-form button,
.balance-filter-form .button-link {
  min-height: 40px;
  border-radius: var(--radius-pill);
  padding: 8px 16px;
}
.balance-health-alert {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  border-radius: var(--radius-lg);
  padding: 16px 20px;
  background: #fff3cd;
  color: var(--warning-strong);
}
.balance-health-alert span {
  display: block;
  margin-bottom: 6px;
  font-weight: 700;
}
.balance-health-alert p {
  margin: 0;
}
.balance-health-alert svg {
  width: 32px;
  height: 32px;
  color: var(--warning);
}
.balance-kpi-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 24px;
}
.balance-stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}
.balance-stat-card {
  display: grid;
  align-content: center;
  gap: 6px;
  min-height: 104px;
  border: 1px solid var(--surface-border);
  border-top: 3px solid var(--pinjaman);
  border-radius: var(--radius-lg);
  padding: 16px;
  background: #fff;
}
.balance-stat-card span {
  color: var(--pinjaman);
  font-size: 11px;
  line-height: 15px;
  font-weight: 800;
  text-transform: uppercase;
}
.balance-stat-card strong {
  color: var(--ink);
  font-size: 18px;
  line-height: 24px;
}
.balance-stat-card small {
  color: var(--mute);
  font-size: 12px;
  line-height: 17px;
}
.balance-kpi-card,
.balance-meta-card {
  position: relative;
  min-height: 124px;
  display: grid;
  align-content: center;
  gap: 8px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--surface-border);
  border-left: 4px solid var(--primary);
  padding: 20px 72px 20px 20px;
  background: #fff;
  box-shadow: var(--surface-shadow);
}
.kpi-card-icon {
  display: grid;
  place-items: center;
  position: absolute;
  right: 20px;
  top: 50%;
  width: 42px;
  height: 42px;
  padding: 10px;
  border-radius: var(--radius-pill);
  transform: translateY(-50%);
  background: var(--primary);
  color: #fff;
}
.kpi-card-icon svg {
  width: 100%;
  height: 100%;
}
.balance-kpi-card span {
  color: var(--primary);
  font-size: 12px;
  line-height: 16px;
  font-weight: 800;
  text-transform: uppercase;
}
.balance-kpi-card strong {
  color: var(--ink);
  font-size: 20px;
  line-height: 26px;
}
.balance-kpi-card small,
.balance-meta-card p {
  color: var(--mute);
  font-size: 13px;
  line-height: 20px;
}
.balance-kpi-warning {
  border-left-color: var(--warning);
}
.balance-kpi-warning .kpi-card-icon {
  background: var(--warning);
}
.balance-kpi-warning span {
  color: var(--warning-strong);
}
.balance-kpi-success {
  border-left-color: var(--positive);
}
.balance-kpi-success .kpi-card-icon {
  background: var(--positive);
}
.balance-kpi-success span {
  color: var(--positive);
}
.balance-detail-card {
  overflow: hidden;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: #fff;
}
.balance-detail-card h3 {
  min-height: 52px;
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 0 20px;
  border-bottom: 1px solid var(--surface-border);
  color: var(--primary);
}
.balance-detail-card .table-scroll {
  margin: 20px;
}
.balance-detail-card th {
  background: var(--canvas-tint);
  color: var(--heading);
}
.balance-detail-card td:last-child {
  text-align: right;
}
.balance-section-row td {
  background: var(--canvas-soft);
  color: var(--primary);
  font-weight: 800;
}
.balance-row-icon {
  display: inline-block;
  width: 12px;
  height: 12px;
  margin-right: 10px;
  border-radius: var(--radius-sm);
  vertical-align: middle;
}
.balance-positive-dot {
  background: var(--positive);
}
.balance-negative-dot {
  background: var(--pinjaman);
}
.balance-warning-dot {
  background: var(--warning);
}
.balance-breakdown-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
}
.balance-breakdown-card {
  overflow: hidden;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  background: #fff;
}
.balance-breakdown-card h3 {
  min-height: 52px;
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 0 20px;
  border-bottom: 1px solid var(--surface-border);
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
}
.balance-breakdown-card .table-scroll {
  margin: 20px;
}
.balance-breakdown-card td:last-child,
.balance-breakdown-card th:last-child {
  text-align: right;
}
.balance-breakdown-empty {
  margin: 20px;
  color: var(--mute);
}
.balance-meta-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
}
.balance-meta-card {
  min-height: 160px;
  align-content: start;
  padding-right: 20px;
}
.balance-meta-info {
  border-left-color: var(--pinjaman);
}
.balance-meta-secondary {
  border-left-color: var(--mute);
}
.profit-period-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin: -4px 0 18px;
}
.profit-period-badge {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border-radius: var(--radius-pill);
  padding: 9px 14px;
  background: var(--primary);
  color: #fff;
  font-size: 12px;
  line-height: 16px;
  font-weight: 800;
}
.profit-period-badge svg {
  width: 15px;
  height: 15px;
}
.profit-period-form {
  display: flex;
  align-items: end;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;
}
.profit-period-form label {
  display: grid;
  gap: 4px;
  color: var(--heading);
  font-size: 12px;
  line-height: 16px;
  font-weight: 800;
}
.profit-period-form input {
  min-height: 36px;
  min-width: 150px;
  border-color: var(--line);
  border-radius: var(--radius-md);
  padding: 7px 10px;
}
.profit-period-form .button-link {
  min-height: 36px;
  border-radius: var(--radius-pill);
  padding: 8px 13px;
  box-shadow: none;
  font-size: 13px;
}
.profit-reset-button {
  background: #fff;
}
.profit-kpi-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 24px;
  margin-bottom: 30px;
}
.profit-kpi-card {
  position: relative;
  min-height: 128px;
  display: grid;
  align-content: center;
  gap: 8px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--surface-border);
  border-left: 4px solid var(--positive);
  padding: 22px 72px 20px 20px;
  background: #fff;
  box-shadow: var(--surface-shadow);
}
.profit-kpi-card span {
  color: var(--positive);
  font-size: 12px;
  line-height: 16px;
  font-weight: 800;
  text-transform: uppercase;
}
.profit-kpi-card strong {
  color: var(--ink);
  font-size: 22px;
  line-height: 28px;
}
.profit-kpi-card small {
  width: max-content;
  border-radius: var(--radius-pill);
  padding: 3px 8px;
  background: var(--positive);
  color: #fff;
  font-size: 12px;
  font-weight: 800;
}
.profit-kpi-cost {
  border-left-color: var(--negative);
}
.profit-kpi-cost .kpi-card-icon,
.profit-kpi-cost small {
  background: var(--negative);
}
.profit-kpi-cost span {
  color: var(--negative);
}
.profit-kpi-net {
  border-left-color: var(--primary);
}
.profit-kpi-net .kpi-card-icon,
.profit-kpi-net small {
  background: var(--primary);
}
.profit-kpi-net span {
  color: var(--primary);
}
.profit-card,
.profit-tabs-card,
.profit-insights-card {
  overflow: hidden;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-lg);
  margin-top: 24px;
  background: #fff;
  box-shadow: var(--surface-shadow);
}
.profit-card-header,
.profit-insights-header {
  min-height: 52px;
  display: flex;
  align-items: center;
  padding: 0 20px;
  background: #fff;
  border-bottom: 1px solid var(--surface-border);
}
.profit-card-header h2,
.profit-insights-header h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--primary);
  font-size: 14px;
  line-height: 20px;
}
.profit-card-header svg,
.profit-insights-header svg {
  width: 16px;
  height: 16px;
}
.profit-card-body {
  padding: 20px;
}
.profit-filter-form {
  display: grid;
  grid-template-columns: repeat(3, minmax(170px, 1fr));
  gap: 18px;
}
.profit-filter-form input,
.profit-filter-form select {
  border-color: var(--line);
  border-radius: var(--radius-md);
  min-height: 42px;
}
.profit-action-row {
  grid-column: 1 / -1;
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.profit-action-row button,
.profit-action-row .button-link {
  min-height: 34px;
  border-radius: var(--radius-pill);
  padding: 7px 13px;
  box-shadow: none;
  font-size: 13px;
}
.profit-action-row .button-link-secondary {
  background: var(--canvas);
  border-color: var(--line);
  color: var(--primary);
}
.profit-export-button {
  background: var(--positive);
}
.profit-print-button {
  background: var(--pinjaman);
}
.profit-tabs-header {
  display: flex;
  align-items: center;
  gap: 0;
  min-height: 50px;
  padding: 0 12px;
  background: #fff;
  border-bottom: 1px solid var(--surface-border);
}
.profit-tabs-header span {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border-radius: var(--radius-md) var(--radius-md) 0 0;
  padding: 12px 18px;
  color: var(--mute);
  font-weight: 800;
}
.profit-tabs-header span.active {
  background: var(--primary-pale);
  color: var(--primary);
}
.profit-tabs-header svg {
  width: 16px;
  height: 16px;
}
.profit-tabs-body {
  min-height: 320px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 32px;
  padding: 28px 24px;
}
.profit-detail-column h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--positive);
  font-size: 18px;
  line-height: 24px;
  margin-bottom: 10px;
}
.profit-detail-column:nth-child(2) h2 {
  color: var(--negative);
}
.profit-detail-column p,
.profit-empty {
  color: var(--mute);
}
.profit-empty {
  min-height: 180px;
  display: grid;
  place-items: center;
  text-align: center;
}
.profit-total-line {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  border-top: 1px solid var(--surface-border);
  padding-top: 16px;
}
.profit-total-line strong {
  color: var(--ink);
}
.profit-insights-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
  padding: 20px;
}
.profit-insight-box {
  border-left: 4px solid var(--pinjaman);
  border-radius: var(--radius-lg);
  padding: 20px;
  box-shadow: inset 0 0 0 1px var(--surface-border);
}
.profit-insight-box h3 {
  margin: 0 0 12px;
  color: var(--ink);
  font-size: 16px;
}
.profit-insight-box p {
  margin: 0 0 8px;
  color: var(--body);
}
.profit-insight-primary {
  border-left-color: var(--primary);
}
.profit-insight-primary strong {
  color: var(--ink);
  font-size: 22px;
}
@media (max-width: 1120px) {
  .dashboard-line-grid,
  .dashboard-home-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (max-width: 760px) {
  .public-nav {
    min-height: auto;
    padding: 14px 0;
    align-items: flex-start;
    flex-direction: column;
  }
  .public-links {
    width: 100%;
    gap: 10px;
    overflow-x: auto;
    padding-bottom: 6px;
  }
  .public-links a {
    flex: 0 0 auto;
  }
  .public-hero {
    padding: 64px 0;
  }
  .public-hero-grid,
  .public-about-grid,
  .public-feature-grid,
  .public-two-grid,
  .public-footer-grid {
    grid-template-columns: 1fr;
  }
  .public-hero h1 {
    font-size: 38px;
    line-height: 46px;
  }
  .public-hero-visual,
  .public-about-visual {
    min-height: 260px;
  }
  .public-section {
    padding: 58px 0;
  }
  .public-section-heading h2 {
    font-size: 29px;
    line-height: 36px;
  }
  .public-footer-bottom {
    display: grid;
  }
  .auth-page {
    padding: 18px;
  }
  .auth-card {
    grid-template-columns: 1fr;
  }
  .auth-visual {
    display: none;
  }
  .auth-form-panel {
    padding: 34px 24px;
  }
  .auth-form-panel .brand-name {
    color: var(--ink);
  }
  .balance-report-card-header {
    align-items: flex-start;
    flex-direction: column;
    padding: 16px;
  }
  .balance-report-card-body {
    padding: 16px;
  }
  .balance-filter-form,
  .balance-export-form,
  .balance-kpi-grid,
  .balance-stat-grid,
  .balance-breakdown-grid,
  .balance-meta-grid,
  .profit-kpi-grid,
  .profit-filter-form,
  .profit-tabs-body,
  .profit-insights-grid {
    grid-template-columns: 1fr;
  }
  .balance-filter-form button,
  .balance-filter-form .button-link,
  .balance-export-form,
  .balance-export-form label,
  .balance-export-form input,
  .balance-export-form button,
  .profit-action-row button,
  .profit-action-row .button-link {
    width: 100%;
  }
  .balance-export-form {
    flex-direction: column;
    align-items: stretch;
  }
  .profit-period-toolbar,
  .profit-period-form {
    width: 100%;
  }
  .profit-period-badge {
    width: 100%;
    justify-content: center;
  }
  .profit-period-form label,
  .profit-period-form input,
  .profit-period-form .button-link {
    width: 100%;
  }
  .profit-tabs-header {
    align-items: stretch;
    flex-direction: column;
    padding: 8px;
  }
  .profit-tabs-header span {
    border-radius: var(--radius-md);
  }
	  .admin-shell {
	    display: block;
	    min-height: 0;
	    min-width: 0;
	    overflow-x: hidden;
	  }
	  .sidebar-collapsed .admin-shell {
	    display: block;
	  }
	  .admin-sidebar {
	    position: static;
	    align-self: start;
	    height: auto;
    gap: 12px;
    padding: 16px;
    max-width: 100vw;
    overflow: hidden;
  }
  .admin-sidebar .sidebar-brand {
    width: auto;
  }
  .sidebar-collapsed .sidebar-brand {
    justify-content: flex-start;
  }
  .sidebar-collapsed .brand-text {
    display: grid;
  }
  .sidebar-collapsed .sidebar-link {
    padding: 10px 12px;
    justify-content: flex-start;
  }
  .sidebar-collapsed .sidebar-label {
    display: inline;
  }
  .sidebar-nav {
    display: grid;
    flex: 0 0 auto;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    min-width: 0;
    max-width: 100%;
    min-height: auto;
    overflow: visible;
    padding: 0;
  }
  .sidebar-nav-group {
    display: contents;
    gap: 8px;
  }
  .sidebar-group-label {
    display: none;
  }
	  .sidebar-link {
	    min-width: 0;
	    gap: 8px;
	    padding: 8px 10px;
	    border-radius: var(--radius-md);
	    font-size: 13px;
	    line-height: 18px;
	    white-space: normal;
	    overflow-wrap: anywhere;
	  }
  .sidebar-icon {
    width: 18px;
    height: 18px;
    flex-basis: 18px;
  }
  .page-shell {
    width: 100%;
    max-width: 100%;
    min-width: 0;
    padding: 24px 16px 40px;
  }
  .admin-topbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-start;
    gap: 8px;
    margin-bottom: 24px;
    margin-left: -12px;
    margin-right: -12px;
    padding: 12px;
  }
  .admin-topbar > .button-link {
    flex: 1 1 140px;
    min-width: 0;
    justify-content: center;
    text-align: center;
    white-space: normal;
  }
  .admin-topbar .language-form {
    flex: 1 1 170px;
    min-width: 0;
  }
  .admin-topbar .language-form label {
    display: grid;
    gap: 4px;
  }
  .admin-topbar .language-form select {
    width: 100%;
    min-width: 0;
  }
  .admin-topbar .logout-form {
    margin-left: auto;
  }
  .admin-topbar .logout-form button {
    white-space: nowrap;
  }
  .page-header {
    align-items: flex-start;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 16px;
  }
  .page-header h1 {
    margin-bottom: 0;
  }
  .page-header p {
    text-align: left;
  }
  .page-actions {
    justify-content: flex-start;
  }
  .summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .cash-summary-primary,
  .cash-summary-secondary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .cash-summary-section {
    padding: 14px;
  }
  .page-shell .cash-manual-panel,
  .page-shell .cash-transactions-panel {
    padding: 0;
  }
  .cash-transactions-panel > .cash-tools-grid {
    grid-template-columns: 1fr;
    margin: 0 14px 14px;
  }
  .cash-transactions-panel > .cash-results-panel {
    margin: 0 14px 14px;
  }
  .line-chart-card {
    grid-template-rows: auto auto auto;
  }
  .line-chart-header {
    min-height: 52px;
    padding: 0 16px;
  }
  .line-chart-header h2 {
    font-size: 15px;
    line-height: 20px;
  }
  .line-chart-body {
    padding: 18px 12px 12px;
  }
  .report-bar-chart-visual {
    height: 240px;
  }
  .report-line-chart-visual {
    height: 260px;
  }
  .two-column {
    grid-template-columns: 1fr;
  }
	.member-export-grid {
	  grid-template-columns: 1fr;
	}
	.member-export-button {
	  width: 100%;
	}
	.form-grid-two,
	.section-heading-row {
	  grid-template-columns: 1fr;
	}
	.section-heading-row {
	  display: grid;
	}
	  .page-shell .panel,
	  .page-shell .summary-card {
	    border-radius: var(--radius-lg);
	    padding: 14px;
	  }
	  .page-shell .summary-grid .summary-card {
	    padding-right: 68px;
	  }
  .inline-approval-form,
  .inline-rejection-form,
  .inline-repayment-form,
  .filter-form {
    min-width: 0;
  }
  .review-cell {
    min-width: 220px;
  }
  .inline-approval-form,
  .inline-repayment-form {
    grid-template-columns: 1fr;
  }
  .inline-rejection-form,
  .filter-form {
    grid-template-columns: 1fr;
  }
  .filter-form button,
  .filter-form .button-link {
    width: 100%;
    justify-self: stretch;
  }
  .filter-form .date-range-controls { grid-column: 1 / -1; gap: 6px; }
  .filter-form .filter-actions {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .filter-form .filter-actions button,
  .filter-form .filter-actions .button-link { width: 100%; }
  .filter-form .filter-actions > :only-child { grid-column: 1 / -1; }
  .profit-period-form .date-range-controls { width: 100%; gap: 6px; }
  .profit-period-form .filter-actions {
    display: grid;
    width: 100%;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .profit-period-form .profit-export-label { grid-column: 1 / -1; }
  .profit-period-form .filter-actions > * { width: 100%; }
  .profit-period-form .date-range-controls input { min-width: 0; }
  .inline-approval-form input,
  .inline-rejection-form input,
  .inline-repayment-form input,
  .inline-approval-form button,
  .inline-rejection-form button,
  .inline-repayment-form button {
    width: 100%;
  }
  .table-scroll td:last-child {
    min-width: 220px;
  }
  .narrow-panel {
    max-width: none;
  }
  .member-shell {
    padding: 24px 16px 40px;
  }
  .member-topbar {
    align-items: flex-start;
    gap: 12px;
    margin-bottom: 32px;
  }
  .member-topbar .sidebar-brand {
    width: 100%;
  }
  .member-nav {
    gap: 8px;
  }
  .member-nav a {
    padding: 8px 10px;
    font-size: 14px;
    line-height: 20px;
  }
  .member-topbar .logout-form {
    margin-left: auto;
  }
  .member-topbar .language-form {
    width: 100%;
  }
  .member-topbar .button-secondary {
    padding: 8px 14px;
    font-size: 14px;
    line-height: 20px;
  }
	  .member-profile-shell .summary-grid {
	    grid-template-columns: repeat(2, minmax(0, 1fr));
	  }
	  .profile-identity-card {
	    align-items: flex-start;
	    flex-direction: column;
	    gap: 18px;
	    padding: 20px;
	  }
	  .profile-identity-meta {
	    width: 100%;
	    min-width: 0;
	    padding-top: 16px;
	    padding-left: 0;
	    border-top: 1px solid #dbe3f0;
	    border-left: 0;
	  }
	  .profile-secondary-grid {
	    grid-template-columns: 1fr;
	  }
	  .member-profile-shell .summary-card,
	  .member-profile-shell .panel,
	  .member-loan-requests-shell .panel {
	    border-radius: var(--radius-lg);
	  }
  .member-profile-shell .summary-card {
    gap: 8px;
  }
  .member-profile-shell .summary-card:first-child {
    grid-column: auto;
  }
	  .summary-card strong {
	    font-size: 24px;
	    line-height: 30px;
	    overflow-wrap: anywhere;
	  }
  .detail-grid {
    grid-template-columns: 1fr;
    gap: 16px;
  }
  .member-loan-requests-shell .two-column {
    gap: 16px;
  }
  .member-loan-requests-shell form button {
    width: 100%;
  }
}
@media (max-width: 420px) {
  h1 {
    font-size: 32px;
    line-height: 34px;
  }
  .member-shell {
    padding: 20px 12px 32px;
  }
  .page-shell {
    padding: 20px 12px 32px;
  }
  .admin-sidebar {
    padding: 14px 12px;
  }
  .summary-grid {
    grid-template-columns: 1fr;
  }
  .member-profile-shell .summary-grid {
    grid-template-columns: 1fr;
  }
	  .profile-identity-main {
	    align-items: flex-start;
	  }
	  .profile-identity-meta {
	    grid-template-columns: 1fr;
	  }
	  .profile-details-panel .detail-grid {
	    grid-template-columns: 1fr;
	  }
  .member-nav,
  .language-form,
  .member-topbar .logout-form {
    width: 100%;
  }
  .member-nav a,
  .language-form select,
  .member-topbar .logout-form button {
    width: 100%;
    text-align: center;
  }
  .brand-logo {
    width: 42px;
    height: 42px;
    flex-basis: 42px;
  }
  .brand-name {
    font-size: 20px;
    line-height: 24px;
  }
  .brand-subtitle {
    white-space: normal;
  }
  .table-scroll {
    margin-inline: -4px;
    padding-inline: 4px;
  }
  .member-loan-requests-shell .panel {
    border-radius: var(--radius-lg);
  }
}
.loan-warning { border-left: 5px solid var(--warning); background: var(--warning-pale); }
.loan-card-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 16px; margin-top: 16px; }
.loan-summary-card { background: var(--canvas); border: 1px solid var(--line); border-radius: var(--radius-lg); padding: 16px; }
.loan-summary-card header { display: flex; justify-content: space-between; gap: 12px; }
.loan-summary-card dl { margin: 12px 0 0; display: grid; gap: 8px; }
.loan-summary-card dl div { display: flex; justify-content: space-between; gap: 12px; }
.loan-summary-card dd { margin: 0; font-weight: 700; text-align: right; }
.loan-overdue, .loan-overdue-row { background: var(--negative-pale); }
.overdue-label, .loan-overdue-row strong { color: var(--negative); font-weight: 800; }
button:disabled { cursor: not-allowed; opacity: .55; }
/* Loan review has a dedicated form layout rather than the compact table grid. */
.loan-review-modal .review-modal-card { width: min(760px, 100%); padding: 22px; }
.loan-review-modal .review-modal-header { align-items: center; margin-bottom: 20px; }
.loan-review-modal .review-modal-header h2 { font-size: 20px; line-height: 28px; color: var(--ink); }
.loan-review-modal .detail-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px 24px; }
.loan-review-modal .detail-grid > div { min-width: 0; gap: 6px; align-content: start; }
.loan-review-modal .detail-grid strong { line-height: 1.5; overflow-wrap: anywhere; }
.loan-review-modal .loan-review-member { grid-column: span 2; }
.loan-review-modal .loan-review-member strong { font-size: 17px; }
.loan-review-modal .loan-review-purpose { grid-column: span 2; }
.loan-review-modal .loan-review-provenance { grid-column: auto; }
.loan-review-modal .loan-review-provenance strong { font-size: 13px; font-weight: 500; color: var(--mute); }
.loan-review-modal .review-modal-actions { gap: 16px; margin-top: 18px; }
.loan-review-modal .inline-approval-form { grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: 16px; align-items: start; }
.loan-review-modal .review-action label { gap: 8px; font-size: 13px; line-height: 20px; }
.loan-review-modal .review-action input { min-height: 42px; padding: 10px 12px; font-size: 14px; border-radius: var(--radius-md); }
.loan-review-modal .loan-review-guidance, .loan-review-modal .loan-fee-preview,
.loan-review-modal .loan-review-note, .loan-review-modal .inline-approval-form > p { grid-column: 1 / -1; }
.loan-review-modal .loan-review-guidance { margin-top: -8px; color: var(--mute); font-size: 12px; line-height: 18px; }
.loan-review-modal .loan-fee-preview { margin: 0; padding: 12px 14px; border: 1px solid var(--line-soft); border-radius: var(--radius-md); background: var(--canvas-soft); font-size: 13px; line-height: 22px; }
.loan-review-modal .table-actions { justify-content: flex-end; margin: 0; }
.loan-review-modal .review-action button { min-height: 42px; min-width: 112px; padding: 10px 18px; }
.loan-review-modal .inline-rejection-form { grid-template-columns: minmax(0, 1fr) auto; align-items: end; gap: 12px; margin: 0; padding-top: 20px; border-top: 1px solid var(--line-soft); }
@media (max-width: 600px) {
  .loan-review-modal { padding: 12px; }
  .loan-review-modal .review-modal-card { padding: 18px; max-height: calc(100dvh - 24px); }
  .loan-review-modal .review-modal-header { gap: 12px; margin-bottom: 20px; }
  .loan-review-modal .review-modal-header h2 { font-size: 18px; line-height: 24px; }
  .loan-review-modal .review-modal-close { flex-shrink: 0; }
  .loan-review-modal .detail-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
  .loan-review-modal .loan-review-purpose, .loan-review-modal .loan-review-provenance { grid-column: 1 / -1; }
  .loan-review-modal .inline-approval-form, .loan-review-modal .inline-rejection-form { grid-template-columns: minmax(0, 1fr); }
  .loan-review-modal .review-action button { width: 100%; }
}

@media (max-width: 1120px) {
  .tagihan-period-header {
    align-items: stretch;
    flex-direction: column;
  }
  .tagihan-period-form {
    width: 100%;
    max-width: none;
    margin: 0;
  }
}
@media (max-width: 760px) {
  .page-shell .tagihan-period-panel,
  .page-shell .tagihan-suspension-panel {
    padding: 0;
  }
  .tagihan-period-header,
  .tagihan-suspension-header {
    padding: 14px 16px;
  }
  .tagihan-period-form {
    grid-template-columns: 1fr;
  }
  .tagihan-period-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .tagihan-period-actions > button,
  .tagihan-period-actions > .button-link {
    width: 100%;
    padding-inline: 10px;
  }
  .tagihan-suspension-header {
    display: flex;
    flex-wrap: wrap;
  }
  .panel > .tagihan-import-guidance,
  .panel > .tagihan-config-details,
  .panel > .tagihan-import-form {
    margin-inline: 16px;
  }
  .tagihan-suspension-panel > .tagihan-suspension-history {
    margin-inline: 16px;
  }
  .tagihan-preview-panel th,
  .tagihan-preview-panel td {
    padding-inline: 10px;
  }
}
@media (max-width: 420px) {
  .tagihan-suspension-header {
    align-items: stretch;
    flex-direction: column;
  }
  .tagihan-suspension-header button {
    width: 100%;
  }
}

`

func (s *Server) staticCSS(c *gin.Context) {
	c.Data(http.StatusOK, "text/css; charset=utf-8", []byte(appCSS))
}

func (s *Server) staticVendorAsset(c *gin.Context) {
	name := strings.TrimPrefix(c.Param("file"), "/")
	if name == "" || strings.Contains(name, "..") || !strings.HasSuffix(name, ".js") {
		c.Status(http.StatusNotFound)
		return
	}
	c.FileFromFS("static/vendor/"+name, http.FS(staticAssetFS))
}

func (s *Server) staticImageAsset(c *gin.Context) {
	name := strings.TrimPrefix(c.Param("file"), "/")
	if name == "" || strings.Contains(name, "..") || !strings.HasSuffix(name, ".png") {
		c.Status(http.StatusNotFound)
		return
	}
	c.FileFromFS("static/images/"+name, http.FS(staticAssetFS))
}
