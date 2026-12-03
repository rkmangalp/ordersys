import { useEffect, useState } from "react";
import { request } from "./api.js";

function PasswordField({ label, name, isNew = false, confirm = false }) {
  return (
    <label>
      {label}
      <input
        name={name}
        type="password"
        required
        autoComplete={isNew ? "new-password" : "current-password"}
        minLength={isNew && !confirm ? 15 : undefined}
        aria-describedby={isNew ? "password-guidance" : undefined}
      />
    </label>
  );
}

export default function App() {
  const [user, setUser] = useState(null);
  const [checking, setChecking] = useState(true);
  const [mode, setMode] = useState("login");
  const [view, setView] = useState("products");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [products, setProducts] = useState(null);
  const [page, setPage] = useState(1);
  const [lookup, setLookup] = useState("");
  const [detail, setDetail] = useState(null);
  const [showResponse, setShowResponse] = useState(false);
  useEffect(() => {
    let active = true;
    request("/auth/me")
      .then((data) => {
        if (active) setUser(data.user);
      })
      .catch((err) => {
        if (active && err.status !== 401)
          setError("Cannot reach OrderSys. Check that the backend is running.");
      })
      .finally(() => {
        if (active) setChecking(false);
      });
    return () => {
      active = false;
    };
  }, []);
  useEffect(() => {
    if (!user || view !== "products") return;
    let active = true;
    setError("");
    request(`/products/?page=${page}&page_size=10`)
      .then((data) => {
        if (active) setProducts(data);
      })
      .catch((err) => {
        if (active) {
          setError(err.message);
          if (err.status === 401) {
            setUser(null);
            setProducts(null);
          }
        }
      });
    return () => {
      active = false;
    };
  }, [user, page, view]);

  function switchMode(next) {
    setMode(next);
    setError("");
    setNotice("");
  }
  async function submitAuth(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const values = Object.fromEntries(new FormData(form));
    if (mode === "register" && values.password !== values.confirm_password) {
      setError("Passwords do not match.");
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      if (mode === "register") {
        await request("/auth/register", {
          method: "POST",
          body: JSON.stringify({
            username: values.username,
            email: values.email,
            password: values.password,
          }),
        });
        form.reset();
        setMode("login");
        setNotice("Account created. Sign in with your username or email.");
      } else {
        const data = await request("/auth/login", {
          method: "POST",
          body: JSON.stringify(values),
        });
        form.reset();
        setUser(data.user);
        setView("products");
        setPage(1);
      }
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  async function logout() {
    setBusy(true);
    setError("");
    try {
      await request("/auth/logout", { method: "POST" });
      setUser(null);
      setProducts(null);
      setDetail(null);
      setMode("login");
      setNotice("You have signed out.");
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  async function changePassword(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const values = Object.fromEntries(new FormData(form));
    if (values.new_password !== values.confirm_password) {
      setError("New passwords do not match.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await request("/auth/password", {
        method: "PUT",
        body: JSON.stringify({
          current_password: values.current_password,
          new_password: values.new_password,
        }),
      });
      form.reset();
      setUser(null);
      setProducts(null);
      setDetail(null);
      setMode("login");
      setNotice(
        "Password changed. All sessions have been signed out. Sign in with your new password.",
      );
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  async function findProduct(event) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setDetail(null);
    try {
      setDetail(await request(`/products/${encodeURIComponent(lookup)}`));
    } catch (err) {
      setError(err.message);
      if (err.status === 401) {
        setUser(null);
        setProducts(null);
      }
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="/" aria-label="OrderSys home">
          <span className="brand-mark">O</span>OrderSys
        </a>
        <p className="eyebrow">ORDER & INVENTORY</p>
        <nav aria-label="Main navigation">
          <button
            className={view === "products" ? "nav-item active" : "nav-item"}
            onClick={() => {
              setView("products");
              setError("");
            }}
          >
            ▦ <span>Products</span>
          </button>
          <button
            className={view === "settings" ? "nav-item active" : "nav-item"}
            onClick={() => {
              setView("settings");
              setError("");
            }}
          >
            ⚙ <span>Account settings</span>
          </button>
        </nav>
        <div className="sidebar-bottom">
          <span className="connection-dot" /> Your inventory workspace
          <p>Built one principle at a time.</p>
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <span>
            Workspace <span className="slash">/</span>{" "}
            {user
              ? view === "products"
                ? "Products"
                : "Account settings"
              : "Welcome"}
          </span>
          <div className="topbar-account">
            {user ? (
              <>
                <span className="avatar">
                  {(user.username || user.email)[0].toUpperCase()}
                </span>
                <span>{user.username || user.email}</span>
                <button
                  className="text-button"
                  disabled={busy}
                  onClick={logout}
                >
                  Sign out
                </button>
              </>
            ) : (
              <span className="badge">OrderSys · Local workspace</span>
            )}
          </div>
        </header>
        <main>
          {error && (
            <div className="alert error" role="alert">
              {error}
            </div>
          )}
          {notice && (
            <div className="alert success" role="status">
              {notice}
            </div>
          )}
          {checking ? (
            <div className="loading" role="status">
              Opening your workspace…
            </div>
          ) : !user ? (
            <div className="welcome-layout">
              <section className="welcome-copy">
                <span className="section-label">
                  A CLEARER VIEW OF YOUR BUSINESS
                </span>
                <h1>
                  Everything in order.
                  <br />
                  <span>Starting with you.</span>
                </h1>
                <p>
                  One place for your products, your inventory, and what comes
                  next. Sign in to your OrderSys workspace.
                </p>
                <div className="feature-list">
                  <div>
                    <span>01</span>
                    <div>
                      <h3>A connected catalog</h3>
                      <p>Your product data, organized and ready.</p>
                    </div>
                  </div>
                  <div>
                    <span>02</span>
                    <div>
                      <h3>The right access</h3>
                      <p>Customer and administrator permissions.</p>
                    </div>
                  </div>
                  <div>
                    <span>03</span>
                    <div>
                      <h3>Your account, protected</h3>
                      <p>Secure sessions and password controls.</p>
                    </div>
                  </div>
                </div>
                <div className="inventory-illustration" aria-hidden="true">
                  <div className="box box-back" />
                  <div className="box box-front">
                    <span>O</span>
                  </div>
                  <span className="illustration-caption">
                    GOOD SYSTEMS START WITH GOOD FOUNDATIONS
                  </span>
                </div>
              </section>
              <section className="auth-card" aria-labelledby="auth-title">
                <div
                  className="auth-tabs"
                  role="group"
                  aria-label="Account access"
                >
                  <button
                    className={mode === "login" ? "selected" : ""}
                    disabled={busy}
                    onClick={() => switchMode("login")}
                  >
                    Sign in
                  </button>
                  <button
                    className={mode === "register" ? "selected" : ""}
                    disabled={busy}
                    onClick={() => switchMode("register")}
                  >
                    Create account
                  </button>
                </div>
                <div className="card-heading">
                  <span className="small-mark">↗</span>
                  <h2 id="auth-title">
                    {mode === "login"
                      ? "Welcome back"
                      : "Make yourself at home"}
                  </h2>
                  <p>
                    {mode === "login"
                      ? "Enter your details to continue."
                      : "Create your OrderSys account to get started."}
                  </p>
                </div>
                <form key={mode} onSubmit={submitAuth}>
                  <fieldset disabled={busy}>
                    {mode === "register" ? (
                      <>
                        <label>
                          Username
                          <input
                            name="username"
                            required
                            minLength={3}
                            maxLength={32}
                            pattern="[A-Za-z0-9_]{3,32}"
                            autoComplete="username"
                            placeholder="e.g. rkmangal"
                          />
                          <small>3–32 letters, numbers, or underscores.</small>
                        </label>
                        <label>
                          Email address
                          <input
                            name="email"
                            type="email"
                            required
                            maxLength={254}
                            autoComplete="email"
                            placeholder="you@example.com"
                          />
                        </label>
                      </>
                    ) : (
                      <label>
                        Username or email
                        <input
                          name="identifier"
                          required
                          maxLength={254}
                          autoComplete="username"
                          placeholder="Enter your username or email"
                        />
                      </label>
                    )}
                    <PasswordField
                      label={
                        mode === "register" ? "Create a password" : "Password"
                      }
                      name="password"
                      isNew={mode === "register"}
                    />
                    {mode === "register" && (
                      <>
                        <p className="field-help" id="password-guidance">
                          Use a passphrase of at least 15 characters (maximum 72
                          UTF-8 bytes). Spaces are welcome.
                        </p>
                        <PasswordField
                          label="Confirm password"
                          name="confirm_password"
                          isNew
                          confirm
                        />
                      </>
                    )}
                    <button className="primary-button full" type="submit">
                      {busy
                        ? "Please wait…"
                        : mode === "login"
                          ? "Sign in to OrderSys →"
                          : "Create account →"}
                    </button>
                  </fieldset>
                </form>
                <p className="auth-footer">
                  {mode === "login" ? "New here?" : "Already have an account?"}{" "}
                  <button
                    className="text-button"
                    disabled={busy}
                    onClick={() =>
                      switchMode(mode === "login" ? "register" : "login")
                    }
                  >
                    {mode === "login" ? "Create an account" : "Sign in"}
                  </button>
                </p>
              </section>
            </div>
          ) : view === "settings" ? (
            <section className="settings-page">
              <span className="section-label">YOUR WORKSPACE</span>
              <h1>Account settings</h1>
              <p className="lead">
                Manage your account and keep your access secure.
              </p>
              <div className="settings-grid">
                <section className="panel">
                  <h2>Profile</h2>
                  <dl>
                    <dt>Username</dt>
                    <dd>{user.username || "Not set (use email to sign in)"}</dd>
                    <dt>Email</dt>
                    <dd>{user.email}</dd>
                    <dt>Role</dt>
                    <dd>
                      <span className="badge">{user.role}</span>
                    </dd>
                  </dl>
                </section>
                <section className="panel">
                  <h2>Change password</h2>
                  <p className="muted">
                    Confirm your current password first. Changing it signs out
                    every session, including this one.
                  </p>
                  <form onSubmit={changePassword}>
                    <fieldset disabled={busy}>
                      <PasswordField
                        name="current_password"
                        label="Current password"
                      />
                      <PasswordField
                        name="new_password"
                        label="New password"
                        isNew
                      />
                      <p id="password-guidance" className="field-help">
                        At least 15 characters, at most 72 UTF-8 bytes.
                      </p>
                      <PasswordField
                        name="confirm_password"
                        label="Confirm new password"
                        isNew
                        confirm
                      />
                      <button className="primary-button" type="submit">
                        {busy ? "Updating…" : "Update password"}
                      </button>
                    </fieldset>
                  </form>
                </section>
              </div>
            </section>
          ) : (
            <section className="products-page">
              <div className="page-heading">
                <div>
                  <span className="section-label">YOUR CATALOG</span>
                  <h1>Products</h1>
                  <p className="lead">A little order goes a long way.</p>
                </div>
                <span className="badge">
                  {user.role === "admin"
                    ? "Administrator"
                    : "Customer · View access"}
                </span>
              </div>
              <div className="stat-grid">
                <div className="stat-card">
                  <span>Total products</span>
                  <strong>{products?.meta.total ?? "—"}</strong>
                  <small>Across your catalog</small>
                </div>
                <div className="stat-card">
                  <span>Current page</span>
                  <strong>{page.toString().padStart(2, "0")}</strong>
                  <small>10 products per page</small>
                </div>
                <div className="stat-card accent">
                  <span>Signed in as</span>
                  <strong>{user.username || "Member"}</strong>
                  <small>Your workspace is ready</small>
                </div>
              </div>
              <section className="panel catalog">
                <div className="panel-heading">
                  <h2>Product catalog</h2>
                  <button
                    className="text-button"
                    onClick={() => setShowResponse(!showResponse)}
                  >
                    {showResponse ? "Hide API response" : "View API response"}
                  </button>
                </div>
                <div className="table-scroll">
                  <table>
                    <thead>
                      <tr>
                        <th>Product</th>
                        <th>SKU</th>
                        <th>Category</th>
                        <th>Price</th>
                      </tr>
                    </thead>
                    <tbody>
                      {products?.data?.map((product) => (
                        <tr key={product.id}>
                          <td>
                            <strong>{product.name}</strong>
                            <small>{product.description}</small>
                          </td>
                          <td>
                            <code>{product.sku}</code>
                          </td>
                          <td>{product.category}</td>
                          <td>
                            {new Intl.NumberFormat("en-US", {
                              style: "currency",
                              currency: "USD",
                            }).format(product.price_cents / 100)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {products && !products.data?.length && (
                  <div className="empty-state">
                    <span>▦</span>
                    <h3>A fresh start for your catalog</h3>
                    <p>
                      No products here yet. Products added through the admin API
                      will appear here.
                    </p>
                  </div>
                )}
                {!products && (
                  <p className="empty-state">
                    {error
                      ? "Catalog could not be loaded."
                      : "Loading your catalog…"}
                  </p>
                )}
                <div className="pagination">
                  <span>{products?.meta.total ?? 0} products</span>
                  <div>
                    <button
                      className="secondary-button"
                      disabled={page <= 1}
                      onClick={() => setPage(page - 1)}
                    >
                      ← Previous
                    </button>
                    <button
                      className="secondary-button"
                      disabled={!products || page >= products.meta.total_pages}
                      onClick={() => setPage(page + 1)}
                    >
                      Next →
                    </button>
                  </div>
                </div>
                {showResponse && (
                  <pre className="json-response">
                    {JSON.stringify(products, null, 2)}
                  </pre>
                )}
              </section>
              <section className="panel lookup">
                <div>
                  <h2>Find a product</h2>
                  <p className="muted">Look up a specific product by its ID.</p>
                </div>
                <form onSubmit={findProduct}>
                  <label className="sr-only" htmlFor="product-id">
                    Product ID
                  </label>
                  <input
                    id="product-id"
                    value={lookup}
                    onChange={(e) => setLookup(e.target.value)}
                    placeholder="Enter a product ID"
                    required
                  />
                  <button className="secondary-button" disabled={busy}>
                    Find product →
                  </button>
                </form>
                {detail && (
                  <pre className="json-response">
                    {JSON.stringify(detail, null, 2)}
                  </pre>
                )}
              </section>
            </section>
          )}
        </main>
        <footer className="page-footer">
          OrderSys <span>Thoughtful systems. One step at a time.</span>
        </footer>
      </div>
    </div>
  );
}
