import { useEffect, useMemo, useState } from "react";

const API_BASE_URL = "http://localhost:8080";

type LC = {
    id: string;
    importer: string;
    exporter: string;
    issuingBank: string;
    advisingBank: string;
    status: string;
    amount: number;
    goodsDescriptionHash: string;
    documentsHash: string;
    rejectionReason: string;
    fundingReference: string;
    paymentReference: string;
    paidAt: string;
    createdAt: string;
    updatedAt: string;
};

type Balances = {
    balances: Record<string, number>;
};

type Actor = "importer" | "exporter" | "issuingbank" | "advisingbank";

type Session = {
    actor: Actor;
    token: string;
    expiresAt: number;
};

type Message = {
    type: "ok" | "error";
    text: string;
};

type WorkflowAction = {
    label: string;
    path: string;
    body: Record<string, unknown>;
    danger?: boolean;
};

const actors: { id: Actor; label: string; password: string }[] = [
    { id: "importer", label: "Importer", password: "importerpw" },
    { id: "exporter", label: "Exporter", password: "exporterpw" },
    { id: "issuingbank", label: "Issuing Bank", password: "issuingbankpw" },
    { id: "advisingbank", label: "Advising Bank", password: "advisingbankpw" },
];

const statusSteps = [
    "REQUESTED",
    "ISSUED",
    "ADVISED",
    "CONFIRMED",
    "DOCUMENTS_SUBMITTED",
    "DOCUMENTS_ADVISED",
    "PAID",
];

export function App() {
    const [session, setSession] = useState<Session | null>(() => {
        const raw = localStorage.getItem("lcSession");
        return raw ? JSON.parse(raw) : null;
    });
    const [loginActor, setLoginActor] = useState<Actor>("importer");
    const [password, setPassword] = useState("importerpw");
    const [lcID, setLCID] = useState("LC001");
    const [goodsHash, setGoodsHash] = useState("goods-hash");
    const [documentsHash, setDocumentsHash] = useState("docs-hash");
    const [rejectReason, setRejectReason] = useState("Documents mismatch");
    const [amount, setAmount] = useState(100000);
    const [lc, setLC] = useState<LC | null>(null);
    const [lcs, setLCs] = useState<LC[]>([]);
    const [balances, setBalances] = useState<Balances | null>(null);
    const [rejectedFrom, setRejectedFrom] = useState<Record<string, string>>({});
    const [busy, setBusy] = useState("");
    const [message, setMessage] = useState<Message | null>(null);

    const currentStep = useMemo(() => {
        if (!lc) return -1;
        if (lc.status === "REJECTED") {
            return statusSteps.indexOf(rejectedFrom[lc.id] ?? "DOCUMENTS_SUBMITTED");
        }
        return statusSteps.indexOf(lc.status);
    }, [lc, rejectedFrom]);

    const action = useMemo(() => {
        if (!session || !lc) return null;
        return primaryAction(
            session.actor,
            lc.status,
            lcID,
            documentsHash,
            rejectReason,
        );
    }, [session, lc, lcID, documentsHash, rejectReason]);
    const rejectAction = useMemo(() => {
        if (!session || !lc) return null;
        if (
            (session.actor === "advisingbank" &&
                lc.status === "DOCUMENTS_SUBMITTED") ||
            (session.actor === "issuingbank" && lc.status === "DOCUMENTS_ADVISED")
        ) {
            return {
                label: "Reject Documents",
                path: "/lc/reject-documents",
                body: { id: lcID, reason: rejectReason },
                danger: true,
            } satisfies WorkflowAction;
        }
        return null;
    }, [session, lc, lcID, rejectReason]);

    async function request(path: string, options?: RequestInit) {
        const headers: Record<string, string> = {
            "Content-Type": "application/json",
        };
        if (session?.token) {
            headers.Authorization = `Bearer ${session.token}`;
        }
        const response = await fetch(`${API_BASE_URL}${path}`, {
            headers,
            ...options,
        });
        const text = await response.text();
        const data = text ? JSON.parse(text) : null;
        if (!response.ok) {
            throw new Error(data?.error ?? response.statusText);
        }
        return data;
    }

    async function login() {
        setBusy("login");
        setMessage(null);
        try {
            const data = await request("/auth/login", {
                method: "POST",
                body: JSON.stringify({ actor: loginActor, password }),
            });
            const nextSession = data as Session;
            localStorage.setItem("lcSession", JSON.stringify(nextSession));
            setSession(nextSession);
        } catch (error) {
            setMessage({
                type: "error",
                text: error instanceof Error ? error.message : "Login failed",
            });
        } finally {
            setBusy("");
        }
    }

    function logout() {
        localStorage.removeItem("lcSession");
        setSession(null);
        setBalances(null);
        setLC(null);
        setLCs([]);
    }

    async function refresh() {
        setBusy("refresh");
        try {
            if (!session) return;
            await loadBalances();
            await loadLCs();
        } catch (error) {
            setMessage({
                type: "error",
                text: error instanceof Error ? error.message : "Request failed",
            });
        } finally {
            setBusy("");
        }
    }

    async function run(
        label: string,
        path: string,
        body: unknown,
        after: "lc" | "balances" | "none" = "lc",
    ): Promise<boolean> {
        setBusy(label);
        setMessage(null);
        try {
            await request(path, { method: "POST", body: JSON.stringify(body) });
            setMessage({ type: "ok", text: `${label} submitted` });
            if (after === "lc") {
                await loadLCs();
                await loadBalances();
            }
            if (after === "balances") await loadBalances();
            return true;
        } catch (error) {
            setMessage({
                type: "error",
                text: error instanceof Error ? error.message : "Request failed",
            });
            return false;
        } finally {
            setBusy("");
        }
    }

    async function loadBalances() {
        setBalances(await request("/balances"));
    }

    async function loadLCs() {
        const data = await request("/lcs");
        const nextLCs = Array.isArray(data) ? (data as LC[]) : [];
        setLCs(nextLCs);
        if (nextLCs.length === 0) {
            setLC(null);
            return;
        }

        const selected = nextLCs.find((item) => item.id === lcID) ?? nextLCs[0];
        setLCID(selected.id);
        setLC(selected);
    }

    function selectLC(id: string) {
        setLCID(id);
        setLC(lcs.find((item) => item.id === id) ?? null);
    }

    function clearCurrentLC() {
        setLC(null);
        setLCID(`LC${String(lcs.length + 1).padStart(3, "0")}`);
    }

    async function rejectDocuments() {
        if (!lc || !rejectAction) return;
        const rejectedStage = lc.status;
        const ok = await run(rejectAction.label, rejectAction.path, rejectAction.body);
        if (ok) {
            setRejectedFrom((current) => ({ ...current, [lc.id]: rejectedStage }));
        }
    }

    useEffect(() => {
        refresh();
    }, [session]);

    return (
        <main className="shell compact-shell">
            <header className="topbar">
                <div>
                    <h1>LC System</h1>
                    {session && <p>{actorLabel(session.actor)}</p>}
                </div>
                <div className="top-actions">
                    {session && (
                        <button className="secondary compact" onClick={logout}>
                            Logout
                        </button>
                    )}
                </div>
            </header>

            {!session ? (
                <section className="panel login">
                    <div className="panel-title">Sign In</div>
                    <div className="login-grid">
                        <label>
                            Actor
                            <select
                                value={loginActor}
                                onChange={(event) => {
                                    const actor = event.target.value as Actor;
                                    setLoginActor(actor);
                                    setPassword(
                                        actors.find((item) => item.id === actor)?.password ?? "",
                                    );
                                }}
                            >
                                {actors.map((actor) => (
                                    <option value={actor.id} key={actor.id}>
                                        {actor.label}
                                    </option>
                                ))}
                            </select>
                        </label>
                        <label>
                            Password
                            <input
                                type="password"
                                value={password}
                                onChange={(event) => setPassword(event.target.value)}
                            />
                        </label>
                        <button onClick={login} disabled={!!busy}>
                            Login
                        </button>
                    </div>
                </section>
            ) : (
                <section className="workflow-grid">
                    <div className="panel workflow">
                        {(lcs.length > 0 || session.actor === "importer") && (
                            <div
                                className={
                                    session.actor === "importer" && lcs.length > 0 && lc
                                        ? "workflow-head"
                                        : "workflow-head full"
                                }
                            >
                                <label>
                                    LC
                                    {lcs.length > 0 && (lc || session.actor !== "importer") ? (
                                        <select
                                            value={lcID}
                                            onChange={(event) => selectLC(event.target.value)}
                                        >
                                            {lcs.map((item) => (
                                                <option value={item.id} key={item.id}>
                                                    {item.id}
                                                </option>
                                            ))}
                                        </select>
                                    ) : (
                                        <input
                                            value={lcID}
                                            onChange={(event) => setLCID(event.target.value)}
                                        />
                                    )}
                                </label>
                                {session.actor === "importer" && lcs.length > 0 && lc && (
                                    <button className="secondary" onClick={clearCurrentLC} disabled={!!busy}>
                                        New
                                    </button>
                                )}
                            </div>
                        )}

                        {lc ? (
                            <>
                                <div className="summary">
                                    <div>
                                        <strong>{lc.id}</strong>
                                        <span>{lc.status.replaceAll("_", " ")}</span>
                                    </div>
                                    <strong>{lc.amount}</strong>
                                </div>

                                <div className="timeline compact-timeline">
                                    {statusSteps.map((step, index) => (
                                        <div
                                            className={`step ${index <= currentStep ? "done" : ""}`}
                                            key={step}
                                        >
                                            <span>{index <= currentStep ? "✓" : index + 1}</span>
                                            {shortStatus(step)}
                                        </div>
                                    ))}
                                </div>

                                <div className="action-panel">
                                    {action ? (
                                        <>
                                            {(action.path === "/lc/submit-documents" ||
                                                action.path === "/lc/reject-documents") && (
                                                    <div className="action-inputs">
                                                        {action.path === "/lc/submit-documents" && (
                                                            <label>
                                                                Documents Hash
                                                                <input
                                                                    value={documentsHash}
                                                                    onChange={(event) =>
                                                                        setDocumentsHash(event.target.value)
                                                                    }
                                                                />
                                                            </label>
                                                        )}
                                                        {action.path === "/lc/reject-documents" && (
                                                            <label>
                                                                Rejection Reason
                                                                <input
                                                                    value={rejectReason}
                                                                    onChange={(event) =>
                                                                        setRejectReason(event.target.value)
                                                                    }
                                                                />
                                                            </label>
                                                        )}
                                                    </div>
                                                )}
                                            <button
                                                className={
                                                    action.danger
                                                        ? "danger primary-action"
                                                        : "primary-action"
                                                }
                                                onClick={() =>
                                                    run(action.label, action.path, action.body)
                                                }
                                                disabled={!!busy}
                                            >
                                                {action.label}
                                            </button>
                                        </>
                                    ) : (
                                        <div className="empty compact-empty">
                                            No action for {actorLabel(session.actor)} at this status
                                        </div>
                                    )}
                                    {rejectAction && (
                                        <div className="reject-compact">
                                            <label>
                                                Rejection Reason
                                                <input
                                                    value={rejectReason}
                                                    onChange={(event) =>
                                                        setRejectReason(event.target.value)
                                                    }
                                                />
                                            </label>
                                            <button
                                                className="danger"
                                                onClick={rejectDocuments}
                                                disabled={!!busy}
                                            >
                                                Reject
                                            </button>
                                        </div>
                                    )}
                                </div>

                                <dl className="details-grid">
                                    <dt>Goods Hash</dt>
                                    <dd>{lc.goodsDescriptionHash || "-"}</dd>
                                    <dt>Documents Hash</dt>
                                    <dd>{lc.documentsHash || "-"}</dd>
                                    <dt>Funding</dt>
                                    <dd>{lc.fundingReference || "-"}</dd>
                                    <dt>Payment</dt>
                                    <dd>{lc.paymentReference || "-"}</dd>
                                    <dt>Updated</dt>
                                    <dd>{lc.updatedAt || "-"}</dd>
                                </dl>
                            </>
                        ) : (
                            session.actor === "importer" ? (
                                <div className="create-panel">
                                    <label>
                                        Amount
                                        <input
                                            type="number"
                                            value={amount}
                                            onChange={(event) =>
                                                setAmount(Number(event.target.value))
                                            }
                                        />
                                    </label>
                                    <label>
                                        Goods Hash
                                        <input
                                            value={goodsHash}
                                            onChange={(event) => setGoodsHash(event.target.value)}
                                        />
                                    </label>
                                    <div className="create-actions">
                                        <button
                                            onClick={() =>
                                                run("Mint", "/token/mint", { amount }, "balances")
                                            }
                                            disabled={!!busy}
                                        >
                                            Mint
                                        </button>
                                        <button
                                            onClick={() =>
                                                run("Create LC", "/lc/create", {
                                                    id: lcID,
                                                    goodsDescriptionHash: goodsHash,
                                                    amount,
                                                })
                                            }
                                            disabled={!!busy}
                                        >
                                            Create
                                        </button>
                                    </div>
                                </div>
                            ) : (
                                <div className="empty compact-empty">No LC available</div>
                            )
                        )}
                    </div>

                    <aside className="panel compact-balances">
                        <div className="panel-title">Balances</div>
                        {balances ? (
                            <>
                                <Balance
                                    label="Importer"
                                    value={balances.balances.ImporterOrgMSP}
                                />
                                <Balance
                                    label="Issuing Bank"
                                    value={balances.balances.IssuingBankOrgMSP}
                                />
                                <Balance
                                    label="Exporter"
                                    value={balances.balances.ExporterOrgMSP}
                                />
                            </>
                        ) : (
                            <div className="empty compact-empty">No balances</div>
                        )}
                    </aside>
                </section>
            )}

            {message && <div className={`toast ${message.type}`}>{message.text}</div>}
        </main>
    );
}

function primaryAction(
    actor: Actor,
    status: string,
    id: string,
    documentsHash: string,
    reason: string,
): WorkflowAction | null {
    if (actor === "issuingbank" && status === "REQUESTED") {
        return { label: "Issue LC", path: "/lc/issue", body: { id } };
    }
    if (actor === "advisingbank" && status === "ISSUED") {
        return { label: "Advise LC", path: "/lc/advise", body: { id } };
    }
    if (actor === "exporter" && status === "ADVISED") {
        return { label: "Confirm LC", path: "/lc/confirm", body: { id } };
    }
    if (actor === "exporter" && status === "CONFIRMED") {
        return {
            label: "Submit Documents",
            path: "/lc/submit-documents",
            body: { id, documentsHash },
        };
    }
    if (actor === "advisingbank" && status === "DOCUMENTS_SUBMITTED") {
        return {
            label: "Advise Documents",
            path: "/lc/advise-documents",
            body: { id },
        };
    }
    if (actor === "issuingbank" && status === "DOCUMENTS_ADVISED") {
        return {
            label: "Accept and Pay",
            path: "/lc/accept-documents",
            body: { id },
        };
    }
    return null;
}

function Balance({ label, value }: { label: string; value?: number }) {
    return (
        <div className="balance-row">
            <span>{label}</span>
            <strong>{value ?? 0}</strong>
        </div>
    );
}

function shortStatus(status: string) {
    return status
        .replace("DOCUMENTS_SUBMITTED", "DOCS SENT")
        .replace("DOCUMENTS_ADVISED", "DOCS ADVISED")
        .replaceAll("_", " ");
}

function actorLabel(actor: Actor) {
    return actors.find((item) => item.id === actor)?.label ?? actor;
}
