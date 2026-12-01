import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { ApiError, isApiError } from '../../lib/problem';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { useCan } from '../../lib/permissions';
import { PageHeader, SectionCard } from '../../components/PageHeader';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Select, Textarea } from '../../components/Form';
import { Banner, ErrorState, LoadingState } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { OptionsEditor } from './OptionsEditor';
import { TestCaseEditor } from './TestCaseEditor';
import { AttachmentEditor, attachmentViewsToPending, type PendingAttachment } from './AttachmentEditor';
import {
  emptyQuestionValues,
  parseTags,
  questionEditorSchema,
  type QuestionEditorValues,
} from './questionSchema';
import type { QuestionWriteInput, TestCase } from '../../types/api';

const CODE_LANGUAGES = [
  { value: 'PYTHON', label: 'Python 3.14' },
  { value: 'JAVASCRIPT', label: 'JavaScript (Node 24)' },
  { value: 'GO', label: 'Go 1.26' },
  { value: 'JAVA', label: 'Java 21' },
];

function defaultTestCases(): TestCase[] {
  return [
    { position: 1, input: '', expected_output: '', is_hidden: false },
    { position: 2, input: '', expected_output: '', is_hidden: true },
  ];
}

export function QuestionEditorPage() {
  const { id } = useParams<{ id: string }>();
  const isEdit = Boolean(id);
  const navigate = useNavigate();
  const toast = useToast();
  const canUpload = useCan('media.write');
  const canReadKey = useCan('questions.read_answer_key');

  const questionQuery = useQuery({
    queryKey: queryKeys.question(id ?? ''),
    queryFn: () => api.questions.get(id ?? ''),
    enabled: isEdit,
    refetchInterval: 9 * 60 * 1000,
  });

  const testCaseQuery = useQuery({
    queryKey: queryKeys.questionTestCases(id ?? ''),
    queryFn: () => api.questions.testCases(id ?? ''),
    enabled: isEdit && canReadKey,
    retry: false,
  });

  const form = useForm<QuestionEditorValues>({
    resolver: zodResolver(questionEditorSchema),
    defaultValues: emptyQuestionValues(),
  });
  const { register, handleSubmit, reset, setValue, watch, setError, formState } = form;
  const { errors, isSubmitting } = formState;
  const selectedType = watch('type');

  const [attachments, setAttachments] = useState<PendingAttachment[]>([]);
  const [testCases, setTestCases] = useState<TestCase[]>(defaultTestCases);
  const [testCaseError, setTestCaseError] = useState<string | null>(null);
  const [submitError, setSubmitError] = useState<unknown>(null);
  const [partialQuestionId, setPartialQuestionId] = useState<string | null>(null);
  const initializedQuestionRef = useRef<string | null>(null);
  const initializedTestCasesRef = useRef<string | null>(null);

  useEffect(() => {
    const question = questionQuery.data;
    if (!question || initializedQuestionRef.current === question.id) return;
    initializedQuestionRef.current = question.id;
    reset({
      type: question.type,
      body: question.body,
      difficulty: question.difficulty,
      tags: question.tags.join(', '),
      answer_guideline: question.answer_guideline ?? '',
      code_language: question.code_language ?? '',
      starter_code: question.starter_code ?? '',
      options: question.options.map((option, index) => ({
        position: index + 1,
        body: option.body,
        is_correct: Boolean(option.is_correct),
        weight: option.weight == null ? '0' : String(option.weight),
      })),
    });
    setAttachments(attachmentViewsToPending(question.attachments));
  }, [questionQuery.data, reset]);

  useEffect(() => {
    const question = questionQuery.data;
    if (!question || initializedQuestionRef.current !== question.id) return;
    setAttachments((current) =>
      current.map((item) => {
        const fresh = question.attachments.find((attachment) => attachment.media_id === item.media_id);
        return fresh ? { ...item, url: fresh.url } : item;
      }),
    );
  }, [questionQuery.data]);

  useEffect(() => {
    const data = testCaseQuery.data;
    const key = id ?? 'new';
    if (!data || initializedTestCasesRef.current === key) return;
    initializedTestCasesRef.current = key;
    if (data.test_cases.length > 0) {
      setTestCases(
        data.test_cases.map((testCase, index) => ({ ...testCase, position: index + 1 })),
      );
    }
  }, [testCaseQuery.data, id]);

  const reloadAll = () => {
    initializedQuestionRef.current = null;
    initializedTestCasesRef.current = null;
    setSubmitError(null);
    setPartialQuestionId(null);
    void questionQuery.refetch();
    void testCaseQuery.refetch();
  };

  const changeType = (next: QuestionEditorValues['type']) => {
    setValue('type', next, { shouldValidate: true });
    setValue('options', emptyQuestionValues(next).options, { shouldValidate: false });
    if (next !== 'CODING') {
      setValue('code_language', '');
      setValue('starter_code', '');
    }
  };

  const validateTestCases = (): boolean => {
    if (selectedType !== 'CODING') return true;
    if (testCases.length < 1 || testCases.length > 20) {
      setTestCaseError('Isi 1 sampai 20 test case.');
      return false;
    }
    if (!testCases.some((testCase) => !testCase.is_hidden)) {
      setTestCaseError('Minimal satu test case harus terlihat.');
      return false;
    }
    if (!testCases.some((testCase) => testCase.is_hidden)) {
      setTestCaseError('Minimal satu test case harus tersembunyi.');
      return false;
    }
    setTestCaseError(null);
    return true;
  };

  const buildPayload = (values: QuestionEditorValues): QuestionWriteInput => {
    const { tags } = parseTags(values.tags);
    const isOptionType = values.type === 'MULTIPLE_CHOICE' || values.type === 'WEIGHTED_CHOICE';
    const payload: QuestionWriteInput = {
      type: values.type,
      body: values.body.trim(),
      difficulty: values.difficulty,
      tags,
      answer_guideline: values.answer_guideline.trim() || null,
      code_language: values.type === 'CODING' ? (values.code_language || null) : null,
      starter_code: values.type === 'CODING' ? values.starter_code || null : null,
      attachment_media_ids: attachments.map((attachment) => attachment.media_id),
    };
    if (isOptionType) {
      payload.options = values.options.map((option, index) => ({
        position: index + 1,
        body: option.body.trim(),
        is_correct: values.type === 'MULTIPLE_CHOICE' ? option.is_correct : false,
        ...(values.type === 'WEIGHTED_CHOICE' ? { weight: Number(option.weight) } : {}),
      }));
    }
    return payload;
  };

  const onSubmit = handleSubmit(async (values) => {
    if (partialQuestionId) {
      setSubmitError(
        new Error('Soal sudah tersimpan; simpan ulang dinonaktifkan agar tidak membuat duplikat. Muat ulang untuk memperbaiki test case.'),
      );
      return;
    }
    setSubmitError(null);
    setPartialQuestionId(null);
    if (isEdit && selectedType === 'CODING' && !testCaseQuery.data && !testCasesMissing) {
      setSubmitError(
        new Error(
          'Test case soal coding belum dimuat. Muat ulang halaman sebelum menyimpan agar test case tidak tertimpa.',
        ),
      );
      return;
    }
    if (!validateTestCases()) return;
    const payload = buildPayload(values);
    try {
      const question = isEdit
        ? await api.questions.update(id ?? '', { version: questionQuery.data?.version ?? 0, ...payload })
        : await api.questions.create(payload);

      if (payload.type === 'CODING') {
        try {
          await api.questions.replaceTestCases(question.id, {
            version: question.version,
            test_cases: testCases.map((testCase, index) => ({ ...testCase, position: index + 1 })),
          });
        } catch (error) {
          setPartialQuestionId(question.id);
          setSubmitError(error);
          void queryClient.invalidateQueries({ queryKey: ['questions'] });
          void queryClient.invalidateQueries({ queryKey: ['question', question.id] });
          return;
        }
      }

      void queryClient.invalidateQueries({ queryKey: ['questions'] });
      void queryClient.invalidateQueries({ queryKey: ['question', question.id] });
      toast.push({
        tone: 'success',
        title: isEdit ? 'Soal diperbarui' : 'Soal dibuat',
        description: 'Perubahan tersimpan pada bank soal.',
      });
      navigate(`/questions/${question.id}`);
    } catch (error) {
      applyServerFieldErrors(error, setError, [
        'body',
        'difficulty',
        'tags',
        'answer_guideline',
        'code_language',
        'starter_code',
        'options',
      ]);
      setSubmitError(error);
    }
  });

  if (isEdit && questionQuery.isLoading) return <LoadingState label="Memuat soal…" />;
  if (isEdit && questionQuery.error) {
    return <ErrorState error={questionQuery.error} onRetry={() => void questionQuery.refetch()} />;
  }

  const conflict =
    isApiError(submitError) && submitError.problem.code === 'CONCURRENCY_CONFLICT';
  const question = questionQuery.data;
  const testCasesMissing =
    isApiError(testCaseQuery.error) && testCaseQuery.error.status === 404;
  const testCasesBlocked =
    isEdit && selectedType === 'CODING' && !testCaseQuery.data && !testCasesMissing;

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow={isEdit ? 'Edit soal' : 'Soal baru'}
        title={isEdit ? 'Edit soal' : 'Buat soal'}
        description="Tipe soal bersifat permanen setelah dibuat. Perubahan isi memakai optimistic locking berbasis version."
        actions={
          <Link to={isEdit && id ? `/questions/${id}` : '/questions'} className={buttonClasses('secondary')}>
            Batal
          </Link>
        }
      />

      {conflict && (
        <Banner
          tone="warning"
          title="Soal sudah diubah admin lain"
          actions={
            <Button size="sm" variant="secondary" onClick={reloadAll}>
              Muat ulang
            </Button>
          }
        >
          Versi yang Anda buka sudah usang. Muat ulang data terbaru sebelum menyimpan lagi.
        </Banner>
      )}

      {partialQuestionId && (
        <Banner tone="warning" title="Soal tersimpan, test case gagal disimpan">
          <p>Test case belum tersimpan. Muat ulang soal untuk memperbaiki test case; simpan ulang diblokir agar tidak membuat soal duplikat.</p>
          <div className="mt-2">
            <Button size="sm" variant="secondary" onClick={reloadAll}>
              Muat ulang soal & test case
            </Button>
          </div>
        </Banner>
      )}

      {testCasesBlocked && (
        <Banner tone="warning" title="Test case belum dimuat">
          Simpan dinonaktifkan agar test case yang ada tidak tertimpa. Muat ulang soal, lalu coba
          lagi setelah test case tampil.
        </Banner>
      )}

      {submitError ? <ProblemAlert error={submitError} /> : null}

      <form onSubmit={onSubmit} noValidate className="space-y-4">
        <SectionCard title="Isi soal">
          <div className="grid gap-4 lg:grid-cols-2">
            <Field label="Tipe soal" htmlFor="type" required error={errors.type?.message}>
              <Select
                id="type"
                value={selectedType}
                disabled={isEdit}
                onChange={(event) => changeType(event.target.value as QuestionEditorValues['type'])}
              >
                <option value="MULTIPLE_CHOICE">Pilihan ganda</option>
                <option value="ESSAY">Essay</option>
                <option value="WEIGHTED_CHOICE">Pilihan berbobot (Phase 2)</option>
                <option value="CODING">Coding (Phase 3)</option>
              </Select>
            </Field>
            <Field label="Kesulitan" htmlFor="difficulty" required error={errors.difficulty?.message}>
              <Select id="difficulty" {...register('difficulty')}>
                <option value="EASY">Mudah</option>
                <option value="MEDIUM">Sedang</option>
                <option value="HARD">Sulit</option>
              </Select>
            </Field>
            <Field
              label="Teks soal"
              htmlFor="body"
              required
              error={errors.body?.message}
              hint="10–5000 karakter. Pratinjau menampilkan teks apa adanya."
              className="lg:col-span-2"
            >
              <Textarea id="body" rows={8} invalid={!!errors.body} {...register('body')} />
            </Field>
            {selectedType === 'CODING' && (
              <>
                <Field
                  label="Bahasa pemrograman"
                  htmlFor="code_language"
                  required
                  error={errors.code_language?.message}
                >
                  <Select id="code_language" invalid={!!errors.code_language} {...register('code_language')}>
                    <option value="">Pilih bahasa…</option>
                    {CODE_LANGUAGES.map((language) => (
                      <option key={language.value} value={language.value}>
                        {language.label}
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field
                  label="Starter code"
                  htmlFor="starter_code"
                  error={errors.starter_code?.message}
                  hint="Maksimal 64 KiB."
                  className="lg:col-span-2"
                >
                  <Textarea
                    id="starter_code"
                    rows={6}
                    className="font-mono text-xs"
                    invalid={!!errors.starter_code}
                    maxLength={65536}
                    {...register('starter_code')}
                  />
                </Field>
              </>
            )}
            <Field
              label="Tag"
              htmlFor="tags"
              error={errors.tags?.message}
              hint="Pisahkan dengan koma. Huruf kecil, angka, tanda hubung; maksimal 10 tag."
            >
              <Input id="tags" placeholder="postgresql, index" {...register('tags')} />
            </Field>
            <Field
              label="Pedoman jawaban"
              htmlFor="answer_guideline"
              error={errors.answer_guideline?.message}
              hint="Hanya terlihat oleh pemegang questions.read_answer_key."
            >
              <Textarea id="answer_guideline" rows={4} {...register('answer_guideline')} />
            </Field>
          </div>

          <div className="mt-4 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
            <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Pratinjau</p>
            <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed text-slate-700">
              {watch('body') || 'Teks soal akan tampil di sini.'}
            </p>
          </div>
        </SectionCard>

        {(selectedType === 'MULTIPLE_CHOICE' || selectedType === 'WEIGHTED_CHOICE') && (
          <SectionCard title="Opsi jawaban">
            <OptionsEditor
              type={selectedType}
              control={form.control}
              register={register}
              setValue={setValue}
              watch={watch}
              errors={errors}
            />
          </SectionCard>
        )}

        {selectedType === 'CODING' && (
          <SectionCard
            title="Test case coding"
            description={
              canReadKey
                ? 'Test case disimpan terpisah dengan versi soal.'
                : 'Anda tidak memegang questions.read_answer_key, sehingga test case tidak dapat dibaca.'
            }
          >
            {testCaseQuery.isLoading ? (
              <p className="text-sm text-slate-500">Memuat test case…</p>
            ) : (
              <TestCaseEditor
                value={testCases}
                onChange={setTestCases}
                error={testCaseError ?? undefined}
              />
            )}
            {testCaseQuery.error && !testCasesMissing && (
              <ProblemAlert error={testCaseQuery.error} compact />
            )}
          </SectionCard>
        )}

        <SectionCard title="Gambar soal">
          <AttachmentEditor items={attachments} onChange={setAttachments} canUpload={canUpload} />
        </SectionCard>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="submit"
            loading={isSubmitting}
            disabled={testCasesBlocked || Boolean(partialQuestionId)}
          >
            {isEdit ? 'Simpan perubahan' : 'Buat soal'}
          </Button>
          <Link to={isEdit && id ? `/questions/${id}` : '/questions'} className={buttonClasses('secondary')}>
            Batal
          </Link>
          {question && <span className="text-xs text-slate-500">Versi data: {question.version}</span>}
          {submitError instanceof ApiError && (
            <span className="text-xs text-slate-500">Perubahan belum tersimpan.</span>
          )}
        </div>
      </form>
    </div>
  );
}
