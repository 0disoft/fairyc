#include "fc5.h"
typedef __typeof__(engine_empty()) workspace_data;
typedef __typeof__(engine_instruction()) instruction;
typedef __typeof__(engine_function()) function_info;

struct fc5_workspace {
    workspace_data data;
    int ready;
    fc5_description desc;
    size_t pool;
};

struct fc5_image {
    fy_struct_slice code, functions;
    fy_i64_slice constants;
    fy_usize_slice sites;
    size_t values, views, flags, params;
};

_Static_assert(sizeof(size_t)==8 && sizeof(fc5_event)==24, "Linux AMD64 event ABI");
_Static_assert(_Alignof(fc5_workspace)<=_Alignof(max_align_t), "workspace alignment");
_Static_assert(_Alignof(fc5_image)>=_Alignof(instruction) &&
               _Alignof(fc5_image)>=_Alignof(function_info) &&
               sizeof(instruction)%_Alignof(function_info)==0 &&
               sizeof(instruction)%8==0 && sizeof(function_info)%8==0,
               "private image alignment");

size_t fc5_workspace_bytes(void) { return sizeof(fc5_workspace); }
size_t fc5_workspace_alignment(void) { return _Alignof(fc5_workspace); }
size_t fc5_image_alignment(void) { return _Alignof(fc5_image); }

fc5_workspace *fc5_init(void *storage,size_t bytes) {
    if (!storage || bytes<sizeof(fc5_workspace) || (uintptr_t)storage%_Alignof(fc5_workspace)) return NULL;
    fc5_workspace *w=storage;
#ifdef engine_init
    engine_init(&w->data);
#else
    w->data=engine_empty();
#endif
    w->ready=0;
    return w;
}

static fc5_event invalid_event(void) { return (fc5_event){{0,0,0,0,10,0}}; }

fc5_event fc5_compile(fc5_workspace *w,const uint8_t *source,size_t n) {
    if (!w || w->ready || !source || !n || n>65536) return invalid_event();
    w->ready=-1;
    __auto_type raw=engine_compile(&w->data,source,n);
    fc5_event event;
    _Static_assert(sizeof(raw.data)==sizeof(event.data),"event size");
    memcpy(event.data,raw.data,sizeof event.data);
    if (event.data[4]) return event;
    w->desc=(fc5_description){0};
    size_t *m=w->desc.meta;
    w->pool=engine_describe(&w->data,(fy_mut_usize_slice){m,30},(fy_mut_byte_slice){w->desc.digest,64});
    if (!m[0] || m[0]>4096 || !m[1] || m[1]>128 || m[2]>8 || w->pool>m[0]) return invalid_event();
    w->desc.image_bytes=sizeof(fc5_image)+m[0]*(sizeof(instruction)+sizeof(size_t))+
                        m[1]*sizeof(function_info)+w->pool*sizeof(int64_t);
    w->ready=1;
    return event;
}

int fc5_describe(const fc5_workspace *w,fc5_description *out) {
    if (!w || w->ready!=1 || !out) return 0;
    *out=w->desc;
    return 1;
}

const fc5_image *fc5_freeze(const fc5_workspace *w,void *storage,size_t bytes,size_t sizes[4]) {
    if (!w || w->ready!=1 || !storage || !sizes || bytes<w->desc.image_bytes ||
        (uintptr_t)storage%_Alignof(fc5_image)) return NULL;
    const size_t *m=w->desc.meta;
    fc5_image *im=storage;
    instruction *code=(instruction *)(im+1);
    function_info *fn=(function_info *)(code+m[0]);
    int64_t *values=(int64_t *)(fn+m[1]);
    size_t *sites=(size_t *)(values+w->pool);
    size_t s[4]={0};
    if (!engine_freeze(&w->data,(fy_mut_struct_slice){code,m[0]},(fy_mut_i64_slice){values,w->pool},
          (fy_mut_usize_slice){sites,m[0]},(fy_mut_struct_slice){fn,m[1]},(fy_mut_usize_slice){s,4})
        || !s[0] || s[0]>m[0] || s[1]>s[0] || s[2]>s[0] || s[3]>s[0] || m[2]>s[0]-s[3]) return NULL;
    *im=(fc5_image){{code,m[0]},{fn,m[1]},{values,w->pool},{sites,m[0]},s[0],s[1],s[2],m[2]};
    memcpy(sizes,s,sizeof s);
    return im;
}

fc5_event fc5_execute(const fc5_image *im,const uint8_t *input,size_t n,size_t fuel,
        int64_t until,size_t mode,size_t invalid,uint64_t *scratch,size_t words) {
    if (!im || !input || n>1048576 || !scratch) return invalid_event();
    size_t frames=im->functions.length-1;
    if (words<im->values+2*im->views+frames+(im->flags+7)/8) return invalid_event();
    size_t *base=scratch+im->values,*length=base+im->views,*stack=length+im->views;
    __auto_type raw=engine_execute(im->code,im->constants,im->sites,im->functions,input,n,fuel,until,mode,invalid,
        (fy_mut_i64_slice){(int64_t *)scratch,im->values},(fy_mut_usize_slice){base,im->views},
        (fy_mut_usize_slice){length,im->views},(fy_mut_byte_slice){(uint8_t *)(stack+frames),im->flags},
        (fy_mut_usize_slice){stack,frames});
    fc5_event event;
    _Static_assert(sizeof(raw.data)==sizeof(event.data),"event size");
    memcpy(event.data,raw.data,sizeof event.data);
    return event;
}

int fc5_analyze(const fc5_image *im,size_t n,size_t *trace,size_t words,
                const int64_t *bounds,size_t count,fc5_proof *out) {
    if (!im || !out || n>1048576 || (count && (!bounds || count!=3*im->params)) ||
        (words && (!trace || (words!=4*im->code.length && words!=134*im->code.length)))) return 0;
    __auto_type raw=engine_prove(im->code,im->constants,im->sites,im->functions,n,
        (fy_mut_usize_slice){trace,words},(fy_i64_slice){bounds,count});
    _Static_assert(sizeof(raw.data)==sizeof(out->data),"proof size");
    memcpy(out->data,raw.data,sizeof out->data);
    return 1;
}

fc5_conversion fc5_convert(const uint8_t *source,size_t n,uint8_t *out,size_t capacity) {
    if (!source || n>4096 || (!out && capacity)) return (fc5_conversion){{0,10,0}};
    __auto_type raw=engine_convert(source,n,(fy_mut_byte_slice){out,capacity});
    fc5_conversion result;
    _Static_assert(sizeof(raw.data)==sizeof(result.data),"conversion size");
    memcpy(result.data,raw.data,sizeof result.data);
    return result;
}

size_t fc5_layouts(const uint8_t *source,size_t n,size_t *out,size_t words) {
    if (!source || !n || n>65536 || !out || words<2) return 0;
    return engine_layouts(source,n,(fy_mut_usize_slice){out,words});
}
